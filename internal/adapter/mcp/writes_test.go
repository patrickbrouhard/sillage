package mcp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/patrickbrouhard/sillage/internal/adapter/sqlite"
	"github.com/patrickbrouhard/sillage/internal/auth"
	"github.com/patrickbrouhard/sillage/internal/http/handlers"
	"github.com/patrickbrouhard/sillage/internal/transcript"
	"github.com/patrickbrouhard/sillage/internal/video"
)

type exampleProvider struct{}

// Extract fournit une identité stable pour vérifier la réimportation.
func (exampleProvider) Extract(context.Context, string) (video.VideoSource, error) {
	return video.VideoSource{Provider: "youtube", ExternalID: "abc", CanonicalURL: "https://www.youtube.com/watch?v=abc", Title: "Test"}, nil
}

// Fetch fournit un fragment que le stockage relit au véritable format JSON3.
func (exampleProvider) Fetch(context.Context, video.VideoSource) (transcript.Acquisition, error) {
	return transcript.Acquisition{Language: "fr", Content: transcript.TranscriptContent{{StartMS: 83450, Text: "exemple"}}, Source: []byte(`{"events":[{"tStartMs":83450,"segs":[{"utf8":"exemple"}]}]}`)}, nil
}

func TestWriteWorkflow(t *testing.T) {
	for _, version := range supportedProtocolVersions {
		t.Run(version, func(t *testing.T) {
			ctx := context.Background()
			l := testLibrary(t)
			provider := exampleProvider{}
			writers := Writers{Videos: video.NewService(l.videos, provider), Notes: l.notes, Tags: video.NewTagService(sqlite.NewTagRepository(l.db)), Transcripts: transcript.NewService(l.videos, l.stored, provider, l.snapshots)}
			server := httptest.NewUnstartedServer(nil)
			origin := "http://" + server.Listener.Addr().String()
			handler, err := New(ctx, l.readers, []string{origin}, writers)
			if err != nil {
				t.Fatal(err)
			}
			defer handler.Close()
			key := auth.APIKey{ID: "test", WritePermissions: "mcp:note:create mcp:tags:add mcp:transcript:ensure mcp:video:add"}
			server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handler.ServeHTTP(w, r.WithContext(auth.WithAPIKey(r.Context(), key)))
			})
			server.Start()
			defer server.Close()
			client := connectEndpoint(t, server.Client(), server.URL+"/mcp", version)
			list, err := client.ListTools(ctx, &sdk.ListToolsParams{})
			if err != nil || len(list.Tools) != 11 {
				t.Fatal("catalogue", err)
			}
			call := func(name string, args any, success bool) string {
				t.Helper()
				r, err := client.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
				if err != nil || r.IsError == success {
					t.Fatalf("%s: %v %v", name, r, err)
				}
				return r.Content[0].(*sdk.TextContent).Text
			}
			call("add_tags", tagArgs{1, []string{"invalid", " "}}, false)
			for _, created := range []string{"true", "false"} {
				r := call("add_video", importArgs{"https://youtu.be/abc"}, true)
				if !strings.Contains(r, `"created":`+created) {
					t.Fatal(r)
				}
			}
			for _, status := range []string{"fetched", "already_available"} {
				r := call("ensure_transcript", sourceArgs{1, 1}, true)
				if !strings.Contains(r, status) {
					t.Fatal(r)
				}
			}
			if r := call("get_transcript", transcriptInput{VideoID: 1, SourceID: 1, Format: "timed"}, true); !strings.Contains(r, "83450") {
				t.Fatal(r)
			}
			call("add_tags", tagArgs{1, []string{"unexpected", " "}}, false)
			if v, err := l.videos.Get(ctx, 1); err != nil || len(v.Tags) != 0 {
				t.Fatal("partially applied tags", err)
			}
			args := tagArgs{1, []string{"Tech", "tech", "Python"}}
			for range 2 {
				if r := call("add_tags", args, true); strings.Count(r, `"name"`) != 2 {
					t.Fatal(r)
				}
			}
			// Inclure les échappements courts et longs ainsi que du texte UTF-8 multioctet.
			prefix := "nebulosa <>&é東京\n\"\\\t\x00"
			body := prefix + strings.Repeat("x", noteBudget-noteJSONBytes(prefix, 0))
			call("save_note", noteArgs{1, body + "x", 0}, false)
			call("save_note", noteArgs{1, body, 0}, true)
			if r := call("save_note", noteArgs{1, "replacement", 1}, false); !strings.Contains(r, `"code":"permission_denied"`) {
				t.Fatal(r)
			}
			if r := call("save_note", noteArgs{1, body + "x", 1}, false); !strings.Contains(r, `"code":"invalid_arguments"`) {
				t.Fatal(r)
			}
			if r := call("save_note", noteArgs{1, "", 0}, false); !strings.Contains(r, "note_conflict") {
				t.Fatal(r)
			}
			if r := call("search_videos", map[string]string{"query": "nebulosa python"}, true); !strings.Contains(r, `"total":1`) {
				t.Fatal("note and tag missing from search")
			}
			n, err := l.notes.Get(ctx, 1)
			if err != nil || n.ContentMD != body || n.Revision != 1 {
				t.Fatal("stored note differs", err)
			}
		})
	}
}

func TestReimportSelectsExactSource(t *testing.T) {
	lib := testLibrary(t)
	imported, err := exampleProvider{}.Extract(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	v := lib.create(t, time.Now(), video.VideoSource{Provider: "local", Title: "First"}, imported)
	r, err := video.NewService(lib.videos, exampleProvider{}).AddVideo(context.Background(), imported.CanonicalURL)
	if err != nil || r.Created || r.Video.ID != v.ID || r.SourceID != v.Sources[1].ID {
		t.Fatal(r, err)
	}
}

type waitingProvider struct {
	entered chan struct{}
	release chan struct{}
}

// Fetch permet de maintenir une acquisition ouverte sur le vrai endpoint concurrent.
func (p waitingProvider) Fetch(ctx context.Context, s video.VideoSource) (transcript.Acquisition, error) {
	select {
	case p.entered <- struct{}{}:
	case <-ctx.Done():
		return transcript.Acquisition{}, ctx.Err()
	}
	select {
	case <-p.release:
		return exampleProvider{}.Fetch(ctx, s)
	case <-ctx.Done():
		return transcript.Acquisition{}, ctx.Err()
	}
}

func TestRESTAndMCPAcquisitionContention(t *testing.T) {
	for _, first := range []string{"rest", "mcp"} {
		t.Run(first, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			lib := testLibrary(t)
			lib.create(t, time.Now(), video.VideoSource{Provider: "youtube", ExternalID: "abc", Title: "Test"})
			provider := waitingProvider{make(chan struct{}, 2), make(chan struct{})}
			transcripts := transcript.NewService(lib.videos, lib.stored, provider, lib.snapshots)
			server := httptest.NewUnstartedServer(nil)
			origin := "http://" + server.Listener.Addr().String()
			adapter, err := New(ctx, lib.readers, []string{origin}, Writers{Transcripts: transcripts})
			if err != nil {
				t.Fatal(err)
			}
			defer adapter.Close()
			router := chi.NewRouter()
			router.Post("/videos/{video_id}/sources/{source_id}/transcript", handlers.NewTranscriptHandler(transcripts, 5*time.Second).Fetch)
			router.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
				adapter.ServeHTTP(w, r.WithContext(auth.WithAPIKey(r.Context(), auth.APIKey{WritePermissions: "mcp:transcript:ensure"})))
			})
			server.Config.Handler = router
			server.Start()
			defer server.Close()
			client := connectEndpoint(t, server.Client(), server.URL+"/mcp", "2026-07-28")
			run := func(which string) string {
				if which == "mcp" {
					res, err := client.CallTool(ctx, &sdk.CallToolParams{Name: "ensure_transcript", Arguments: sourceArgs{1, 1}})
					if err != nil {
						return err.Error()
					}
					return res.Content[0].(*sdk.TextContent).Text
				}
				req, _ := http.NewRequestWithContext(ctx, "POST", origin+"/videos/1/sources/1/transcript", nil)
				res, err := server.Client().Do(req)
				if err != nil {
					return err.Error()
				}
				defer res.Body.Close()
				data, _ := io.ReadAll(res.Body)
				return string(data)
			}
			done := make(chan string, 1)
			go func() { done <- run(first) }()
			select {
			case <-provider.entered:
			case <-ctx.Done():
				t.Fatal("acquisition did not start")
			}
			second := "mcp"
			if first == "mcp" {
				second = "rest"
			}
			refused := run(second)
			close(provider.release)
			if !strings.Contains(refused, "busy") {
				t.Fatalf("%s: %s", second, refused)
			}
			if res := <-done; !strings.Contains(res, "youtube_auto") {
				t.Fatalf("%s: %s", first, res)
			}
			if len(provider.entered) != 0 {
				t.Fatal("second acquisition reached provider")
			}
		})
	}
}

func TestChunkedWriteTransportLimits(t *testing.T) {
	lib := testLibrary(t)
	v := lib.create(t, time.Now(), video.VideoSource{Provider: "local", Title: "Test"})
	srv := httptest.NewUnstartedServer(nil)
	origin := "http://" + srv.Listener.Addr().String()
	adapter, err := New(context.Background(), lib.readers, []string{origin}, Writers{Notes: lib.notes})
	if err != nil {
		t.Fatal(err)
	}
	defer adapter.Close()
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		grant := ""
		if r.Header.Get("Authorization") == "Bearer fixture" {
			grant = createNote
		}
		adapter.ServeHTTP(w, r.WithContext(auth.WithAPIKey(r.Context(), auth.APIKey{WritePermissions: grant})))
	})
	srv.Start()
	defer srv.Close()
	call := func(tool, args string, size int, writer bool) (int, string) {
		t.Helper()
		payload := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args)
		req, err := http.NewRequest("POST", origin+"/mcp", io.NopCloser(strings.NewReader(payload+strings.Repeat(" ", size-len(payload)))))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("MCP-Protocol-Version", "2025-11-25")
		if writer {
			req.Header.Set("Authorization", "Bearer fixture")
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(data)
	}
	args := fmt.Sprintf(`{"video_id":%d,"expected_revision":0,"content_md":"test"}`, v.ID)
	for _, tc := range []struct {
		name, args string
		size       int
		writer     bool
	}{
		{"save_note", args, MaxRequestBytes + 1, false}, {"get_video", `{"video_id":1}`, MaxRequestBytes + 1, true},
		{"save_note", args, MaxRequestBytes + noteBudget + 1, true},
	} {
		if status, _ := call(tc.name, tc.args, tc.size, tc.writer); status != 413 {
			t.Fatal(tc.name, status)
		}
	}
	if status, body := call("save_note", args, MaxRequestBytes+noteBudget, true); status != 200 || !strings.Contains(body, `"created":true`) {
		t.Fatal(status, body)
	}
}
