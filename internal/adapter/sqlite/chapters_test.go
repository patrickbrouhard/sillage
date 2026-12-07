package sqlite

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/patrickbrouhard/sillage/internal/video"
)

func TestChapterMigrationFromVersion18(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "previous.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 18; i++ {
		if _, err := migrateNext(ctx, db, migrationFiles, names); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`
		INSERT INTO videos (id, created_at) VALUES (9, '2026-10-10T00:00:00.000Z');
		INSERT INTO video_sources (id, video_id, provider, title) VALUES (7, 9, 'youtube', 'Ancienne source');
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	current := openTestDB(t, path)
	v, err := NewVideoRepository(current).Get(ctx, 9)
	if err != nil || v.Sources[0].Chapters.State() != video.ChaptersUnchecked || len(v.Sources[0].Chapters.Items) != 0 {
		t.Fatalf("video = %+v, error = %v", v, err)
	}
}

func TestChapterPublicationSnapshotRollbackAndPurge(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t, filepath.Join(t.TempDir(), "chapters.db"))
	repo := NewVideoRepository(db)
	v, err := repo.Create(ctx, video.Video{CreatedAt: time.Now(), Sources: []video.VideoSource{
		{Provider: "youtube", Title: "A", Chapters: video.ChapterSet{
			Status: video.ChaptersAvailable, Items: []video.Chapter{{StartMS: 10, EndMS: new(int64(20))}},
		}},
		{Provider: "youtube", Title: "B", Chapters: video.ChapterSet{
			Status: video.ChaptersAvailable, Items: []video.Chapter{{StartMS: 300}},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	first := v.Sources[0].ID
	read := func(state video.ChapterStatus, starts ...int64) {
		t.Helper()
		current, err := repo.Get(ctx, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		source := current.Sources[0].Chapters
		if source.State() != state || len(source.Items) != len(starts) {
			t.Fatalf("wrong first source: %+v", source)
		}
		for i, start := range starts {
			if source.Items[i].StartMS != start {
				t.Fatalf("wrong first source: %+v", source)
			}
		}
		other := current.Sources[1].Chapters
		if len(other.Items) != 1 || other.Items[0].StartMS != 300 {
			t.Fatalf("wrong second source: %+v", other)
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := replaceChapters(ctx, tx, v.ID, first, video.ChapterSet{Status: video.ChaptersNone}); err != nil {
		t.Fatal(err)
	}
	read(video.ChaptersAvailable, 10)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	read(video.ChaptersNone)
	err = repo.ReplaceChapters(ctx, v.ID, first, video.ChapterSet{
		Status: video.ChaptersAvailable, Items: []video.Chapter{{StartMS: 30}, {StartMS: 40, EndMS: new(int64(25))}},
	})
	if err == nil {
		t.Fatal("invalid second insert should rollback state and first row")
	}
	read(video.ChaptersNone)
	if err := NewDeletionRepository(db).Delete(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM video_chapters").Scan(&count); err != nil || count != 0 {
		t.Fatalf("remaining rows = %d, error = %v", count, err)
	}
}
