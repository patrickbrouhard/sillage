package sqlite

import (
	"database/sql"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/patrickbrouhard/sillage/internal/library"
	"github.com/patrickbrouhard/sillage/internal/video"
)

const publisherExists = `EXISTS (
			SELECT 1
			FROM video_sources ps
			WHERE ps.video_id = v.id AND ps.publisher_id = ?
		)`

const publisherIn = `v.id IN (
			SELECT ps.video_id
			FROM video_sources ps
			WHERE ps.publisher_id = ?
		)`

// publisherCorpus reproduit la distribution fréquente sans statistiques ni données privées.
func publisherCorpus(t testing.TB, size int) *sql.DB {
	t.Helper()
	db, err := Open(t.Context(), filepath.Join(t.TempDir(), "publisher.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	libraryExec(t, db, fmt.Sprintf(`
		INSERT INTO publishers (provider, external_id) VALUES
			('youtube','frequent'), ('youtube','alternate'), ('youtube','rare'), ('youtube','empty');
		WITH RECURSIVE seq(id) AS (
			SELECT 1 UNION ALL SELECT id + 1 FROM seq WHERE id < %d
		)
		INSERT INTO videos (id, created_at)
		SELECT id, '2026-01-01T00:00:00.000Z' FROM seq;
		INSERT INTO video_sources (video_id, provider, title, publisher_id)
		SELECT id, 'youtube', 'Partie ' || id, 1 + id %% 2 FROM videos;
		INSERT INTO tags (name, identity_key) VALUES ('Recette', 'recette');
		INSERT INTO video_tags (video_id, tag_id)
		SELECT id, 1 FROM videos WHERE id %% 4 = 0;
		INSERT INTO video_sources (video_id, provider, title, publisher_id)
		VALUES (1, 'youtube', 'Seconde source rare', 3);
	`, size))
	return db
}

// BenchmarkLibraryPublisher compare les prédicats seuls et le parcours complet sur le même corpus.
func BenchmarkLibraryPublisher(b *testing.B) {
	for _, size := range []int{1000, 2000, 4000, 8000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			db := publisherCorpus(b, size)
			libraryExec(b, db, `
				DROP INDEX IF EXISTS ix_video_sources_publisher_video;
				CREATE INDEX IF NOT EXISTS ix_video_sources_publisher_id ON video_sources(publisher_id);
			`)
			repo := NewLibraryRepository(db)
			var version string
			if err := db.QueryRow("SELECT sqlite_version()").Scan(&version); err != nil {
				b.Fatal(err)
			}
			b.Logf("SQLite %s, %d vidéos, deux comptes alternés, dates identiques, sans ANALYZE", version, size)
			for _, variant := range []struct{ name, predicate string }{
				{"initial", publisherExists}, {"in", publisherIn}, {"index", publisherExists},
			} {
				if variant.name == "index" {
					libraryExec(b, db, `
						CREATE INDEX ix_video_sources_publisher_video ON video_sources(publisher_id, video_id);
						DROP INDEX ix_video_sources_publisher_id;
					`)
				}
				b.Run(variant.name, func(b *testing.B) {
					frequent := video.PublisherID(1)
					count := "SELECT COUNT(*) FROM videos v WHERE " + variant.predicate
					ids := "SELECT v.id FROM videos v WHERE " + variant.predicate +
						" ORDER BY v.created_at DESC, v.id DESC LIMIT 24 OFFSET ?"
					deep := int64((size/2 - library.PageSize) / library.PageSize)
					for _, scenario := range []struct {
						name, sql string
						args      []any
					}{
						{"total", count, []any{frequent}},
						{"ids-first", ids, []any{frequent, 0}},
						{"ids-deep", ids, []any{frequent, deep * library.PageSize}},
					} {
						b.Run(scenario.name, func(b *testing.B) {
							if size == 4000 {
								logPublisherPlan(b, db, scenario.sql, scenario.args...)
							}
							b.ReportAllocs()
							for b.Loop() {
								rows, err := db.QueryContext(b.Context(), scenario.sql, scenario.args...)
								if err != nil {
									b.Fatal(err)
								}
								for rows.Next() {
									var value int64
									if err := rows.Scan(&value); err != nil {
										b.Fatal(err)
									}
								}
								if err := rows.Err(); err != nil {
									b.Fatal(err)
								}
								rows.Close()
							}
						})
					}
					for _, scenario := range []struct {
						name string
						id   video.PublisherID
						page int64
						sort library.Sort
						tags []video.TagID
					}{
						{"browse-first", 1, 1, library.Newest, nil},
						{"browse-deep", 1, deep + 1, library.Newest, nil},
						{"rare", 3, 1, library.Newest, nil},
						{"empty", 4, 1, library.Newest, nil},
						{"missing", 99, 1, library.Newest, nil},
						{"combined-title", 1, 1, library.TitleAsc, []video.TagID{1}},
						{"unfiltered", 0, 1, library.Newest, nil},
					} {
						if size != 4000 && scenario.name != "browse-first" && scenario.name != "browse-deep" {
							continue
						}
						b.Run(scenario.name, func(b *testing.B) {
							q := library.Query{Page: scenario.page, Sort: scenario.sort, TagIDs: scenario.tags}
							predicate, args := libraryPredicate(q)
							if scenario.id != 0 {
								predicate += " AND " + variant.predicate
								args = append(args, scenario.id)
							}
							b.ReportAllocs()
							for b.Loop() {
								if _, err := repo.browse(b.Context(), q, predicate, args); err != nil {
									b.Fatal(err)
								}
							}
						})
					}
				})
			}
		})
	}
}

func logPublisherPlan(t testing.TB, db *sql.DB, query string, args ...any) {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		t.Log(detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryPublisherPaginationParity(t *testing.T) {
	db := publisherCorpus(t, 100)
	libraryExec(t, db, `
		INSERT INTO videos (created_at) VALUES ('2026-01-01T00:00:00.000Z');
		INSERT INTO video_sources (video_id, provider, title, publisher_id) VALUES
			(2, 'youtube', 'Doublon', 1), (1, 'youtube', 'Autre source', 1);
	`)
	repo := NewLibraryRepository(db)
	service := library.NewService(repo)
	for _, id := range []video.PublisherID{1, 3, 4, 99} {
		seen := map[video.VideoID]bool{}
		for number := int64(1); number <= 4; number++ {
			q := library.Query{PublisherID: &id, Page: number}
			got, err := service.Browse(t.Context(), q)
			if err != nil {
				t.Fatal(err)
			}
			want, err := repo.browse(t.Context(), q, publisherIn, []any{id})
			if err != nil || !reflect.DeepEqual(got, want) || got.HasMore() != (number*24 < got.Total) {
				t.Fatalf("publisher %d page %d: total %d, attendu %d, erreur %v", id, number, got.Total, want.Total, err)
			}
			for _, item := range got.Items {
				if seen[item.ID] || item.ID == 101 {
					t.Fatalf("ID inattendu ou dupliqué: %d", item.ID)
				}
				seen[item.ID] = true
			}
		}
		want := map[video.PublisherID]int{1: 51, 3: 1}[id]
		if len(seen) != want {
			t.Fatalf("publisher %d: %d vidéos, attendu %d", id, len(seen), want)
		}
	}
}

func TestLibraryPublisherMigrationFrom0020(t *testing.T) {
	path := filepath.Join(t.TempDir(), "upgrade.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	for _, name := range names[:20] {
		script, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: script}
	}
	if err := migrate(t.Context(), old, files); err != nil {
		t.Fatal(err)
	}
	libraryExec(t, old, `
		INSERT INTO videos (created_at) VALUES ('2026-01-01T00:00:00.000Z');
		INSERT INTO publishers (provider, external_id) VALUES ('youtube', 'legacy');
		INSERT INTO video_sources (video_id, provider, title, publisher_id)
		VALUES (1, 'youtube', 'Données existantes', 1), (1, 'youtube', 'Seconde source', 1);
	`)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		id := video.PublisherID(1)
		result, err := library.NewService(NewLibraryRepository(db)).Browse(t.Context(), library.Query{PublisherID: &id})
		if err != nil || result.Total != 1 || len(result.Items) != 1 || len(result.Items[0].Sources) != 2 {
			db.Close()
			t.Fatalf("données de migration: %+v, %v", result, err)
		}
		var version, count int
		if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 21 {
			db.Close()
			t.Fatalf("version %d: %v", version, err)
		}
		if err := db.QueryRow(`
			SELECT COUNT(*)
			FROM sqlite_schema
			WHERE name IN ('ix_video_sources_publisher_video', 'ix_video_sources_video_id')
		`).Scan(&count); err != nil || count != 2 {
			db.Close()
			t.Fatalf("index %d: %v", count, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
