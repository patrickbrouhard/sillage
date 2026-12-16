package mcp

import (
	"context"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/patrickbrouhard/sillage/internal/adapter/sqlite"
	"github.com/patrickbrouhard/sillage/internal/auth"
	api "github.com/patrickbrouhard/sillage/internal/http"
	"github.com/patrickbrouhard/sillage/internal/video"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type bearerTransport struct {
	base   http.RoundTripper
	secret string
}

// RoundTrip transmet l'identifiant sur chaque échange du vrai client SDK.
func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.secret)
	return b.base.RoundTrip(r)
}

func TestAuthenticatedSDKClientAndRevocation(t *testing.T) {
	ctx := context.Background()
	library := testLibrary(t)
	repository := sqlite.NewAuthRepository(library.db)
	identity := auth.NewService(repository, time.Hour, time.Hour)
	if err := identity.Initialize(ctx, "owner", "une phrase suffisamment longue"); err != nil {
		t.Fatal(err)
	}
	token, err := identity.Login(ctx, "owner", "une phrase suffisamment longue")
	if err != nil {
		t.Fatal(err)
	}
	keys := auth.NewAPIKeys(repository)
	key, secret, err := keys.Create(ctx, auth.Digest(token), "sdk", nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(nil)
	origin := "http://" + server.Listener.Addr().String()
	mcp, err := New(ctx, library.readers, []string{origin}, Writers{Notes: library.notes, Tags: video.NewTagService(sqlite.NewTagRepository(library.db))})
	if err != nil {
		t.Fatal(err)
	}
	defer mcp.Close()
	handler, err := api.WithAuthentication(api.WithMCP(http.NotFoundHandler(), mcp), identity, origin)
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = api.WithAPIKeys(handler, keys, true)
	server.Start()
	defer server.Close()
	clientHTTP := &http.Client{Transport: bearerTransport{base: server.Client().Transport, secret: secret}}
	session := connectEndpoint(t, clientHTTP, server.URL+"/mcp", "2025-06-18")
	listed, err := session.ListTools(ctx, &sdk.ListToolsParams{})
	if err != nil || len(listed.Tools) != 7 {
		t.Fatal("tools", err)
	}
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "search_videos", Arguments: map[string]any{"query": ""}})
	if err != nil || result.IsError {
		t.Fatal("authenticated read", err)
	}
	for _, tool := range []string{"list_videos", "list_tags", "list_publishers"} {
		if result := call(t, session, tool, map[string]any{}); result.IsError {
			t.Fatalf("authenticated %s: %+v", tool, result)
		}
	}
	if result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "save_note", Arguments: map[string]any{"video_id": 1, "content_md": "x", "expected_revision": 0}}); err == nil && !result.IsError {
		t.Fatal("read key obtained write access")
	}
	// Deux clés qui partagent le même endpoint doivent conserver des catalogues et contrôles distincts.
	v := library.create(t, time.Now(), video.VideoSource{Provider: "local", Title: "Test"})
	for _, scope := range []string{"mcp:note:create", "mcp:note:replace", "mcp:tags:add", "mcp:video:add", "mcp:transcript:ensure"} {
		k, credential, err := keys.CreateScoped(ctx, auth.Digest(token), "agent", nil, scope)
		if err != nil {
			t.Fatal(err)
		}
		c := connectEndpoint(t, &http.Client{Transport: bearerTransport{base: server.Client().Transport, secret: credential}}, server.URL+"/mcp", "2026-07-28")
		catalog, err := c.ListTools(ctx, &sdk.ListToolsParams{})
		if err != nil || len(catalog.Tools) != 8 {
			t.Fatal(scope, catalog, err)
		}
		if scope == createNote || scope == replaceNote {
			revision := int64(0)
			missing := replaceNote
			description := "only create"
			if scope == replaceNote {
				revision = 1
				missing = createNote
				description = "only replace"
			}
			for _, tool := range catalog.Tools {
				if tool.Name != "save_note" {
					continue
				}
				props := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
				r := props["expected_revision"].(map[string]any)
				if !strings.Contains(tool.Description, description) || !strings.Contains(r["description"].(string), description) ||
					r["minimum"] != float64(revision) || (scope == createNote && r["maximum"] != float64(0)) {
					t.Fatal("catalogue incompatible avec la clé", scope, r, tool.Description)
				}
			}
			// Le refus précède la consultation de la cible. Une requête invalide
			// conserve en revanche son erreur de forme, même pour l'autre opération.
			for _, id := range []video.VideoID{v.ID, v.ID + 100} {
				denied := call(t, c, "save_note", noteArgs{id, "privé", 1 - revision})
				if msg := assertCode(t, denied, "permission_denied").Message; !strings.Contains(msg, missing) || strings.Contains(msg, "privé") {
					t.Fatal("unexpected permission message", msg)
				}
			}
			for _, args := range []any{
				noteArgs{0, "x", 1 - revision}, noteArgs{v.ID, "x", -1},
				map[string]any{"video_id": v.ID, "expected_revision": 1 - revision},
				map[string]any{"video_id": v.ID, "expected_revision": 1 - revision, "content_md": "", "extra": true},
			} {
				assertCode(t, call(t, c, "save_note", args), "invalid_arguments")
			}
			result, err := c.CallTool(ctx, &sdk.CallToolParams{Name: "save_note", Arguments: noteArgs{v.ID, scope, revision}})
			if err != nil || result.IsError {
				t.Fatal(scope, result, err)
			}
			if scope == replaceNote {
				// Une sauvegarde de l'éditeur fait échouer la révision précédemment lue.
				if _, err := library.notes.Save(ctx, v.ID, "édition Web", 2); err != nil {
					t.Fatal(err)
				}
				stale, err := c.CallTool(ctx, &sdk.CallToolParams{Name: "save_note", Arguments: noteArgs{v.ID, "agent", 2}})
				if err != nil {
					t.Fatal(err)
				}
				assertCode(t, stale, "note_conflict")
			}
		} else {
			result, err := c.CallTool(ctx, &sdk.CallToolParams{Name: "save_note", Arguments: noteArgs{v.ID, "interdit", 3}})
			if err == nil && !result.IsError {
				t.Fatal("unexpected access", scope)
			}
		}
		if err := keys.Revoke(ctx, k.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := c.ListTools(ctx, &sdk.ListToolsParams{}); err == nil {
			t.Fatal("revoked writer accepted")
		}
	}
	if err := keys.Revoke(ctx, key.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "list_videos", Arguments: map[string]any{}}); err == nil {
		t.Fatal("revoked credential accepted by existing client")
	}
}
