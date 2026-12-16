package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	api "github.com/patrickbrouhard/sillage/internal/http"
	libraryapp "github.com/patrickbrouhard/sillage/internal/library"
	"github.com/patrickbrouhard/sillage/internal/video"
)

func decodeLibraryResult[T any](t *testing.T, result *sdk.CallToolResult) T {
	t.Helper()
	var response T
	if result.IsError {
		t.Fatalf("read failed: %+v", result.StructuredContent)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &response); err != nil {
		t.Fatal(err)
	}
	return response
}

func TestMCPBrowseAndDiscoverLibrary(t *testing.T) {
	lib := testLibrary(t)
	v := lib.create(t, time.Now(), video.VideoSource{Provider: "youtube", Title: "Vidéo"},
		video.VideoSource{Provider: "youtube", Title: "Deuxième avec transcription"},
		video.VideoSource{Provider: "youtube", Title: "Troisième avec média"})
	if _, err := lib.notes.Save(t.Context(), v.ID, "   ", 0); err != nil {
		t.Fatal(err)
	}
	// Un chemin absent suffit à prouver que les listes n'ouvrent aucun fichier.
	if _, err := lib.db.Exec(`
		INSERT INTO publishers (provider, external_id, name) VALUES
			('youtube', 'UCdemo', 'Atelier'), ('youtube', 'UCanother', 'Atelier'), ('youtube', 'UCnameless', NULL);
		UPDATE video_sources SET publisher_id = 1;
		INSERT INTO tags (name, identity_key) VALUES
			('Été avancé', 'été avancé'), ('Café d’été', 'café d’été'), ('Été', 'été'),
			('Ete', 'ete'), ('100% littéral', '100% littéral');
		INSERT INTO video_tags (tag_id, video_id) VALUES (3, 1), (5, 1);
		INSERT INTO transcripts (video_source_id, language, provenance, local_path, last_fetched_at)
			VALUES (2, 'fr', 'manual', 'absent.json3', '2026-01-01T00:00:00.000Z');
		INSERT INTO media_files (video_id, origin_source_id, path, format, size, duration_ms, added_at)
			VALUES (1, 3, 'absent.mp4', 'mp4', 42, 1000, '2026-01-01T00:00:00.000Z');
	`); err != nil {
		t.Fatal(err)
	}
	_, server := endpoint(t, lib.readers, nil)
	session := connect(t, server, "2026-07-28")
	args := map[string]any{"tag_ids": []int{3, 5, 3}, "publisher_id": 1, "has_media": true, "has_transcript": true, "has_note": false}
	page := decodeLibraryResult[listPageDTO[libraryVideoDTO]](t, call(t, session, "list_videos", args))
	if page.Page != 1 || page.PageSize != 24 || page.Total != 1 || page.HasMore || len(page.Items) != 1 {
		t.Fatalf("page %+v", page)
	}
	item := page.Items[0]
	if item.ID != v.ID || item.HasNote || !item.HasMedia || !item.HasTranscript || len(item.Sources) != 3 ||
		item.Sources[0].HasMedia || item.Sources[0].HasTranscript ||
		!item.Sources[1].HasTranscript || !item.Sources[2].HasMedia || len(item.Tags) != 2 {
		t.Fatalf("unexpected summary: %+v", item)
	}
	rest := httptest.NewRecorder()
	api.WithLibrary(http.NotFoundHandler(), lib.readers.Library).ServeHTTP(rest, httptest.NewRequest(http.MethodGet,
		"/api/v1/library?tag_id=3&tag_id=5&publisher_id=1&has_media=true&has_transcript=true&has_note=false", nil))
	var restPage listPageDTO[libraryVideoDTO]
	if rest.Code != http.StatusOK || json.Unmarshal(rest.Body.Bytes(), &restPage) != nil ||
		restPage.Total != page.Total || restPage.Items[0].ID != item.ID ||
		restPage.Items[0].HasTranscript != item.HasTranscript || restPage.Items[0].HasNote != item.HasNote ||
		!reflect.DeepEqual(restPage.Items[0].Tags, item.Tags) {
		t.Fatalf("REST parity: %d %s", rest.Code, rest.Body)
	}
	note := decodeLibraryResult[noteDTO](t, call(t, session, "get_note", map[string]any{"video_id": v.ID}))
	if note.Revision != 1 || note.ContentMD != "   " {
		t.Fatalf("saved blank note lost: %+v", note)
	}

	tags := decodeLibraryResult[listPageDTO[tagDiscoveryDTO]](t,
		call(t, session, "list_tags", map[string]any{"query": " ÉTÉ "}))
	if tags.Total != 3 || tags.PageSize != 50 || tags.Items[0].ID != 3 || tags.Items[0].VideoCount != 1 ||
		tags.Items[1].ID != 1 || tags.Items[1].VideoCount != 0 || tags.Items[2].ID != 2 {
		t.Fatalf("tag matching: %+v", tags)
	}
	literal := decodeLibraryResult[listPageDTO[tagDiscoveryDTO]](t, call(t, session, "list_tags", map[string]any{"query": "%"}))
	if literal.Total != 1 || literal.Items[0].ID != 5 {
		t.Fatalf("wildcard interpreted: %+v", literal)
	}
	publishers := decodeLibraryResult[listPageDTO[publisherDiscoveryDTO]](t,
		call(t, session, "list_publishers", map[string]any{"query": "ATELIER"}))
	if publishers.Total != 2 || publishers.Items[0].VideoCount != 1 || publishers.Items[1].VideoCount != 0 {
		t.Fatalf("publisher matching: %+v", publishers)
	}
	for term, expected := range map[string]int64{"UCnameless": 1, "ucnameless": 0} {
		result := decodeLibraryResult[listPageDTO[publisherDiscoveryDTO]](t,
			call(t, session, "list_publishers", map[string]any{"query": term}))
		if result.Total != expected || (expected == 1 && result.Items[0].Name != nil) {
			t.Fatalf("external identity %q: %+v", term, result)
		}
	}

	for _, test := range []struct{ tool, args string }{
		{"list_videos", `{"page":null}`}, {"list_videos", `{"publisher_id":null}`},
		{"list_videos", `{"has_note":null}`}, {"list_videos", `{"sort":null}`},
		{"list_videos", `{"tag_ids":null}`}, {"list_videos", `{"tag_ids":[null]}`},
		{"list_videos", `{"tag_ids":[1.0]}`}, {"list_videos", `{"tag_ids":[0]}`},
		{"list_videos", `{"publisher_id":9223372036854775808}`},
		{"list_tags", `{"query":null}`}, {"list_publishers", `{"query":1}`},
		{"list_publishers", `{"page":0}`}, {"list_tags", `{"extra":true}`},
		{"list_tags", `{"query":"` + strings.Repeat("é", 201) + `"}`},
	} {
		assertCode(t, call(t, session, test.tool, json.RawMessage(test.args)), "invalid_arguments")
	}
	deep := decodeLibraryResult[listPageDTO[tagDiscoveryDTO]](t, call(t, session, "list_tags", map[string]any{"page": 1001}))
	if deep.Items == nil || len(deep.Items) != 0 || deep.Page != 1001 || deep.Total != 5 || deep.HasMore {
		t.Fatalf("valid page outside catalog: %+v", deep)
	}
	if _, err := lib.db.Exec(`
		WITH RECURSIVE seq(id) AS (
			SELECT 1 UNION ALL SELECT id + 1 FROM seq WHERE id < 52
		)
		INSERT INTO tags (name, identity_key)
		SELECT 'Tag de recette ' || id, 'tag de recette ' || id FROM seq
	`); err != nil {
		t.Fatal(err)
	}
	first := decodeLibraryResult[listPageDTO[tagDiscoveryDTO]](t, call(t, session, "list_tags", map[string]any{"query": "recette"}))
	second := decodeLibraryResult[listPageDTO[tagDiscoveryDTO]](t, call(t, session, "list_tags", map[string]any{"query": "recette", "page": 2}))
	if first.Total != 52 || !first.HasMore || len(first.Items) != 50 || second.Total != 52 ||
		second.HasMore || len(second.Items) != 2 || first.Items[49].ID == second.Items[0].ID {
		t.Fatalf("catalog pages: %+v, %+v", first, second)
	}
	if _, err := lib.db.Exec(`
		WITH RECURSIVE seq(id) AS (
			SELECT 1 UNION ALL SELECT id + 1 FROM seq WHERE id < 52
		)
		INSERT INTO publishers (provider, external_id, name)
		SELECT 'youtube', 'UCrecette' || id, 'Compte de recette ' || id FROM seq
	`); err != nil {
		t.Fatal(err)
	}
	firstPublisher := decodeLibraryResult[listPageDTO[publisherDiscoveryDTO]](t,
		call(t, session, "list_publishers", map[string]any{"query": "recette"}))
	secondPublisher := decodeLibraryResult[listPageDTO[publisherDiscoveryDTO]](t,
		call(t, session, "list_publishers", map[string]any{"query": "recette", "page": 2}))
	if firstPublisher.Total != 52 || !firstPublisher.HasMore || len(firstPublisher.Items) != 50 ||
		secondPublisher.Total != 52 || secondPublisher.HasMore || len(secondPublisher.Items) != 2 ||
		firstPublisher.Items[49].ID >= secondPublisher.Items[0].ID || secondPublisher.Items[1].VideoCount != 0 {
		t.Fatalf("publisher pages: %+v, %+v", firstPublisher, secondPublisher)
	}

}

// oversizedLibrary produit un résumé valide dont le titre dépasse le budget de publication.
type oversizedLibrary struct{}

func (oversizedLibrary) Browse(_ context.Context, q libraryapp.Query) (libraryapp.Page, error) {
	return libraryapp.Page{
		Items: []libraryapp.Item{{
			ID: 1, CreatedAt: time.Now(),
			Sources: []libraryapp.Source{{ID: 1, Provider: "youtube", Title: "PRIVATE-TITLE" + strings.Repeat("<", 4096)}},
		}},
		Number: q.Page, Total: 1,
	}, nil
}

func TestMCPBrowseLibraryOversizedResult(t *testing.T) {
	readers := stubReaders(readStub{})
	readers.Library = oversizedLibrary{}
	_, server := endpoint(t, readers, func(h *Handler) { h.responseBytes = 4096 })
	session := connect(t, server, "2026-07-28")
	result := call(t, session, "list_videos", map[string]any{})
	err := assertCode(t, result, "response_too_large")
	if err.SerializedBytesAtLeast <= 4096 || strings.Contains(result.Content[0].(*sdk.TextContent).Text, "PRIVATE-TITLE") {
		t.Fatalf("oversized library result returned content: %+v", err)
	}
}
