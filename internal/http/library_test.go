package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/patrickbrouhard/sillage/internal/adapter/sqlite"
	"github.com/patrickbrouhard/sillage/internal/library"
)

func TestLibraryREST(t *testing.T) {
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		INSERT INTO videos (created_at) VALUES ('2026-01-01T00:00:00.000Z');
		INSERT INTO video_sources (video_id, provider, title, description)
		VALUES (1, 'youtube', 'Présentation', 'description privée de la liste');
		INSERT INTO tags (name, identity_key) VALUES ('Docker', 'docker'), ('Linux', 'linux');
		INSERT INTO video_tags (video_id, tag_id) VALUES (1, 1), (1, 2);
	`); err != nil {
		t.Fatal(err)
	}
	legacy := http.NotFoundHandler()
	handler := WithLibrary(legacy, library.NewService(sqlite.NewLibraryRepository(db)))
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	for _, query := range []string{
		"tag_id=-1", "tag_id=0", "tag_id=1.0", "tag_id=%2B1", strings.Repeat("tag_id=1&", 33),
		"publisher_id=1&publisher_id=1", "publisher_id=9223372036854775808", "page=0", "page=9223372036854775807",
		"sort=other", "sort=", "sort=newest&sort=oldest", "has_note=True", "has_media=0", "has_transcript=",
		"unknown=yes", "tag_id=%", "tag_id=1;page=2",
	} {
		result := get("/api/v1/library?" + query)
		if result.Code != http.StatusBadRequest || !strings.Contains(result.Body.String(), "bad_request") {
			t.Errorf("%s returned %d %s", query, result.Code, result.Body)
		}
	}
	for _, test := range []struct {
		query               string
		page, total, length int
	}{
		{"", 1, 1, 1},
		{"tag_id=1&tag_id=1&tag_id=2&has_note=false", 1, 1, 1},
		{"tag_id=3", 1, 0, 0},
		{"tag_id=01&tag_id=1&tag_id=002", 1, 1, 1},
		{strings.Repeat("tag_id=01&", 32), 1, 1, 1},
		{"tag_id=09007199254740993&publisher_id=09223372036854775807", 1, 0, 0},
		{"publisher_id=4", 1, 0, 0},
		{"page=1001", 1001, 1, 0},
	} {
		result := get("/api/v1/library?" + test.query)
		var data struct {
			Page     int
			PageSize int `json:"page_size"`
			Total    int
			HasMore  bool `json:"has_more"`
			Items    []json.RawMessage
		}
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &data) != nil ||
			data.Page != test.page || data.PageSize != 24 || data.Total != test.total ||
			data.HasMore || data.Items == nil || len(data.Items) != test.length ||
			strings.Contains(result.Body.String(), "description privée") {
			t.Errorf("%q returned %d %s", test.query, result.Code, result.Body)
		}
	}
}

// BenchmarkLibraryREST mesure la taille réelle d'une page avec son enveloppe et ses relations.
func BenchmarkLibraryREST(b *testing.B) {
	db, err := sqlite.Open(b.Context(), filepath.Join(b.TempDir(), "library-size.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		WITH RECURSIVE seq(id) AS (
			SELECT 1 UNION ALL SELECT id + 1 FROM seq WHERE id < 100
		)
		INSERT INTO videos (id, created_at)
		SELECT id, '2026-01-01T00:00:00.000Z' FROM seq;
		INSERT INTO publishers (provider, external_id, name) VALUES ('youtube', 'UCdemo', 'Les ateliers du code');
		INSERT INTO video_sources (video_id, provider, title, thumbnail_url, duration_ms, publisher_id)
		SELECT id, 'youtube', 'Transactions SQLite — Partie ' || id, 'https://example.test/thumbnail.jpg', 125000, 1
		FROM videos;
		INSERT INTO tags (name, identity_key) VALUES ('Docker', 'docker'), ('Linux', 'linux'), ('SQLite', 'sqlite');
		INSERT INTO video_tags (video_id, tag_id) SELECT videos.id, tags.id FROM videos CROSS JOIN tags;
	`); err != nil {
		b.Fatal(err)
	}
	handler := WithLibrary(http.NotFoundHandler(), library.NewService(sqlite.NewLibraryRepository(db)))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/library?tag_id=1&tag_id=2&sort=title_asc", nil)
	size := 0
	b.ReportAllocs()
	for b.Loop() {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatal(w.Code, w.Body)
		}
		size = w.Body.Len()
	}
	b.ReportMetric(float64(size), "JSON-B/page")
}
