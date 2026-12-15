package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/patrickbrouhard/sillage/internal/library"
	"github.com/patrickbrouhard/sillage/internal/video"
)

func libraryExec(t testing.TB, db *sql.DB, script string) {
	t.Helper()
	if _, err := db.Exec(script); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryBrowse(t *testing.T) {
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	libraryExec(t, db, `
		INSERT INTO videos (id, created_at) VALUES
			(1, '2026-01-01T00:00:00.000Z'), (2, '2026-01-01T00:00:00.000Z'),
			(3, '2026-01-02T00:00:00.000Z'), (4, '2026-01-02T00:00:00.000Z');
		INSERT INTO publishers (id, provider, external_id, name) VALUES
			(1, 'youtube', 'UCfirst', 'Chaîne'), (2, 'youtube', 'UCsecond', NULL),
			(3, 'youtube', 'UCthird', 'Chaîne');
		INSERT INTO video_sources (id, video_id, provider, title, duration_ms, publisher_id) VALUES
			(1, 1, 'youtube', 'Épisode 10', NULL, 1), (2, 1, 'youtube', 'Autre', 42, 2),
			(3, 1, 'youtube', 'Encore', 40, 2), (4, 2, 'youtube', 'épisode 2', 0, 3),
			(5, 3, 'youtube', 'éPISODE 2', 2, 1), (6, 4, 'youtube', '中文', NULL, NULL);
		INSERT INTO tags (id, name, identity_key) VALUES (1,'A','a'), (2,'B','b'), (3,'C','c');
		INSERT INTO video_tags (video_id, tag_id) VALUES (1,1), (1,2), (1,3), (2,1);
		INSERT INTO publisher_tags (publisher_id, tag_id) VALUES (3,2);
		INSERT INTO notes (video_id, content_md, created_at, updated_at, revision) VALUES
			(1, '[01:23](#t=83)', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 1),
			(2, char(9, 10, 160, 8195), '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 1),
			(3, '', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 1);
		INSERT INTO transcripts (video_source_id, language, provenance, last_fetched_at)
			VALUES (2, 'fr', 'manual', '2026-01-01T00:00:00.000Z');
		INSERT INTO media_files (video_id, origin_source_id, path, format, size, duration_ms, added_at) VALUES
			(1, 3, 'missing.mp4', 'mp4', 42, 1000, '2026-01-01T00:00:00.000Z'),
			(4, NULL, 'unassigned.mp4', 'mp4', 42, 1000, '2026-01-01T00:00:00.000Z');
	`)
	service := library.NewService(NewLibraryRepository(db))
	check := func(query library.Query, expected ...video.VideoID) library.Page {
		t.Helper()
		page, err := service.Browse(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]video.VideoID, 0)
		for _, item := range page.Items {
			got = append(got, item.ID)
		}
		if !slices.Equal(got, expected) {
			t.Fatalf("query %+v: IDs %v, want %v", query, got, expected)
		}
		return page
	}

	publisher, yes, no := video.PublisherID(2), true, false
	page := check(library.Query{
		TagIDs: []video.TagID{2, 1, 2}, PublisherID: &publisher,
		HasMedia: &yes, HasTranscript: &yes, HasNote: &yes,
	}, 1)
	item := page.Items[0]
	if page.Total != 1 || page.HasMore() || len(item.Tags) != 3 || len(item.Sources) != 3 ||
		item.Sources[0].HasMedia || item.Sources[0].HasTranscript ||
		item.Sources[1].Publisher == nil || item.Sources[1].Publisher.Name != "" ||
		!item.Sources[1].HasTranscript || !item.Sources[2].HasMedia {
		t.Fatalf("unexpected page: %+v, sources: %+v", page, item.Sources)
	}
	check(library.Query{TagIDs: []video.TagID{1, 2}}, 1)
	check(library.Query{TagIDs: []video.TagID{100}})
	check(library.Query{HasNote: &no}, 4, 3, 2)
	check(library.Query{HasMedia: &no, HasTranscript: &no}, 3, 2)
	check(library.Query{HasMedia: &yes, HasTranscript: &no}, 4)
	check(library.Query{Sort: library.Oldest}, 1, 2, 3, 4)
	check(library.Query{Sort: library.TitleAsc}, 2, 3, 1, 4)
	check(library.Query{Sort: library.TitleDesc}, 4, 1, 2, 3)
	check(library.Query{Sort: library.DurationAsc}, 2, 3, 1, 4)
	check(library.Query{Sort: library.DurationDesc}, 3, 2, 1, 4)
	if got := check(library.Query{Page: library.MaxPage}); got.Total != 4 || got.HasMore() {
		t.Fatalf("unexpected empty page: %+v", got)
	}
}

func TestLibraryPagination(t *testing.T) {
	db := openTestDB(t, filepath.Join(t.TempDir(), "pages.db"))
	libraryExec(t, db, `
		WITH RECURSIVE seq(id) AS (
			SELECT 1 UNION ALL SELECT id + 1 FROM seq WHERE id < 49
		)
		INSERT INTO videos (id, created_at)
		SELECT id, '2026-01-01T00:00:00.000Z' FROM seq
	`)
	service := library.NewService(NewLibraryRepository(db))
	nextID := video.VideoID(49)
	for i, count := range []int{24, 24, 1, 0} {
		page, err := service.Browse(t.Context(), library.Query{Page: int64(i + 1)})
		if err != nil || len(page.Items) != count || page.Total != 49 || page.HasMore() != (i < 2) {
			t.Fatalf("page %d: %+v, %v", i+1, page, err)
		}
		for _, item := range page.Items {
			if item.ID != nextID {
				t.Fatalf("got ID %d, want %d", item.ID, nextID)
			}
			nextID--
		}
	}
}

// TestLibraryConcurrentSnapshot vérifie qu'une écriture non validée n'empêche pas la lecture.
func TestLibraryConcurrentSnapshot(t *testing.T) {
	db := openTestDB(t, filepath.Join(t.TempDir(), "snapshot.db"))
	libraryExec(t, db, `
		INSERT INTO videos (created_at) VALUES ('2026-01-01T00:00:00.000Z');
		INSERT INTO videos (created_at) VALUES ('2026-01-02T00:00:00.000Z');
		INSERT INTO video_sources (video_id, provider, title) VALUES
			(1, 'youtube', 'Première'), (2, 'youtube', 'Seconde');
	`)
	writer, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	if _, err := writer.Exec(`
		INSERT INTO notes (video_id, content_md, created_at, updated_at, revision)
		VALUES (1, char(0), '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 1);
		INSERT INTO tags (name, identity_key) VALUES ('Brouillon', 'brouillon');
		INSERT INTO video_tags (video_id, tag_id) VALUES (1, 1);
	`); err != nil {
		t.Fatal(err)
	}
	service := library.NewService(NewLibraryRepository(db))
	var readers sync.WaitGroup
	for range 8 {
		readers.Go(func() {
			page, err := service.Browse(t.Context(), library.Query{Sort: library.TitleAsc})
			if err != nil || page.Total != 2 || len(page.Items) != 2 || page.Items[0].ID != 1 || page.Items[0].HasNote || len(page.Items[0].Tags) != 0 {
				t.Errorf("read saw unavailable state: %+v, %v", page, err)
			}
		})
	}
	readers.Wait()
	if err := writer.Commit(); err != nil {
		t.Fatal(err)
	}
	yes := true
	page, err := service.Browse(t.Context(), library.Query{HasNote: &yes})
	if err != nil || len(page.Items) != 1 || !page.Items[0].HasNote || len(page.Items[0].Tags) != 1 {
		t.Fatalf("read missed committed note or tag: %+v, %v", page, err)
	}
}

func BenchmarkLibraryV2(b *testing.B) {
	for _, size := range []int{100, 1000, 10000, 50000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			db, err := Open(context.Background(), filepath.Join(b.TempDir(), "measure.db"))
			if err != nil {
				b.Fatal(err)
			}
			defer db.Close()
			libraryExec(b, db, fmt.Sprintf(`
				WITH RECURSIVE seq(id) AS (
					SELECT 1 UNION ALL SELECT id + 1 FROM seq WHERE id < %d
				)
				INSERT INTO videos (id, created_at)
				SELECT id, strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', '2026-01-01', '+' || (id %% 1000) || ' seconds')
				FROM seq;
				INSERT INTO publishers (id, provider, external_id, name)
				VALUES (1, 'youtube', 'UCdemo', 'Éditions'), (2, 'youtube', 'UCanother', NULL);
				INSERT INTO video_sources (id, video_id, provider, title, duration_ms, publisher_id)
				SELECT id, id, 'youtube', 'Épisode ' || (id %% 3000), NULLIF(id %% 15000, 0), 1 + id %% 2 FROM videos;
				INSERT INTO tags (id, name, identity_key) VALUES (1, 'Docker', 'docker'), (2, 'Linux', 'linux');
				INSERT INTO tags (name, identity_key)
				SELECT 'Docker ' || id, 'docker ' || id FROM videos WHERE id %% 10 = 0;
				INSERT INTO publishers (provider, external_id, name)
				SELECT 'youtube', 'UC' || id, 'Atelier ' || id FROM videos WHERE id %% 10 = 0;
				UPDATE video_sources SET publisher_id = 2 + video_id / 10 WHERE video_id %% 10 = 0;
				INSERT INTO video_tags (video_id, tag_id) SELECT id, 1 FROM videos WHERE id %% 2 = 0;
				INSERT INTO video_tags (video_id, tag_id) SELECT id, 2 FROM videos WHERE id %% 3 = 0;
				INSERT INTO transcripts (video_source_id, language, provenance, last_fetched_at)
				SELECT id, 'fr', 'manual', created_at FROM videos WHERE id %% 5 = 0;
				INSERT INTO media_files (video_id, origin_source_id, path, format, size, duration_ms, added_at)
				SELECT id, id, 'video-' || id || '.mp4', 'mp4', 1024, 1000, created_at FROM videos WHERE id %% 7 = 0;
			`, size))
			if _, err := db.Exec(`
				INSERT INTO notes (video_id, content_md, created_at, updated_at, revision)
				SELECT id, ?, created_at, created_at, 1 FROM videos WHERE id % 37 = 0
			`, strings.Repeat(" ", 16000)+"# Note"); err != nil {
				b.Fatal(err)
			}
			service := library.NewService(NewLibraryRepository(db))
			yes, no := true, false
			queries := []struct {
				name  string
				query library.Query
			}{
				// Une page valide au-delà du total isole le comptage et sa transaction.
				{"count", library.Query{Page: library.MaxPage}},
				{"count-filtered", library.Query{Page: library.MaxPage, TagIDs: []video.TagID{1, 2}, HasMedia: &no, HasTranscript: &no, HasNote: &yes}},
				{"newest", library.Query{}},
				{"deep", library.Query{Page: int64((size-1)/library.PageSize + 1)}},
				{"title", library.Query{Sort: library.TitleAsc}},
				{"duration", library.Query{Sort: library.DurationDesc}},
				{"filters", library.Query{TagIDs: []video.TagID{1, 2}, HasMedia: &no, HasTranscript: &no, HasNote: &yes}},
				{"media", library.Query{HasMedia: &yes}},
			}
			for _, scenario := range queries {
				b.Run(scenario.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						if _, err := service.Browse(b.Context(), scenario.query); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
			catalog := video.NewDiscoveryService(NewTagRepository(db), NewPublisherRepository(db))
			b.Run("tag-catalog", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := catalog.DiscoverTags(b.Context(), "docker", 1); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("publisher-catalog", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := catalog.DiscoverPublishers(b.Context(), "atelier", 1); err != nil {
						b.Fatal(err)
					}
				}
			})
			if size == 10000 {
				b.Run("media-before-index", func(b *testing.B) {
					// Cette base temporaire est propre au corpus. Mesurer la même requête
					// sans l'index de présence après tous les scénarios indexés.
					libraryExec(b, db, "DROP INDEX ix_media_files_video_id")
					b.ReportAllocs()
					for b.Loop() {
						if _, err := service.Browse(b.Context(), library.Query{HasMedia: &yes}); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		})
	}
}
