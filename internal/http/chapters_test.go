package http_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/patrickbrouhard/sillage/internal/adapter/filesystem"
	"github.com/patrickbrouhard/sillage/internal/adapter/sqlite"
	"github.com/patrickbrouhard/sillage/internal/deletion"
	api "github.com/patrickbrouhard/sillage/internal/http"
	"github.com/patrickbrouhard/sillage/internal/video"
)

func TestChapterEndpointsAndConcurrentOperations(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(root, "chapters.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := sqlite.NewVideoRepository(db)
	activity := &video.Activity{}
	started, release := make(chan struct{}), make(chan struct{})
	modes := make(chan string, 1)
	old := video.ChapterSet{Status: video.ChaptersAvailable, Items: []video.Chapter{{StartMS: 754250}}}
	source := video.VideoSource{Provider: "youtube", ExternalID: "one", CanonicalURL: "https://youtu.be/one",
		Title: "Old title", DurationMS: new(int64(800000)), Chapters: old}
	second := video.VideoSource{Provider: "youtube", ExternalID: "two", CanonicalURL: "https://youtu.be/two", Title: "Second"}
	v, err := repo.Create(ctx, video.Video{CreatedAt: time.Now(), Sources: []video.VideoSource{source, second}})
	if err != nil {
		t.Fatal(err)
	}
	provider := providerFunc(func(ctx context.Context, url string) (video.VideoSource, error) {
		set := video.ChapterSet{Status: video.ChaptersNone}
		if url == second.CanonicalURL {
			extracted := second
			extracted.Chapters = set
			return extracted, nil
		}
		if url != source.CanonicalURL {
			t.Errorf("unexpected extraction URL: %q", url)
			return video.VideoSource{}, video.ErrMetadataFetchFailed
		}
		extracted := source
		extracted.Title = "Changed title"
		extracted.DurationMS = new(int64(1000000))
		select {
		case mode := <-modes:
			switch mode {
			case "wait":
				close(started)
				select {
				case <-release:
				case <-ctx.Done():
					return video.VideoSource{}, ctx.Err()
				}
			case "mismatch":
				extracted.ExternalID = "another"
			case "invalid":
				set = video.ChapterSet{}
			case "timeout":
				return video.VideoSource{}, context.DeadlineExceeded
			}
		default:
			t.Error("unexpected provider call")
		}
		extracted.Chapters = set
		return extracted, nil
	})
	service := video.NewService(repo, provider)
	handler := api.NewRouter(nil, nil, nil, nil, nil, nil, service, time.Second)
	handler = api.WithChapters(handler, video.NewChapterService(repo, provider, activity), 10*time.Second)
	handler = api.WithDeletion(handler, deletion.NewService(sqlite.NewDeletionRepository(db), filesystem.NewPurge(root, root, root), activity))
	detail := fmt.Sprintf("/api/v1/videos/%d", v.ID)
	path := fmt.Sprintf("%s/sources/%d/chapters", detail, v.Sources[0].ID)
	otherPath := fmt.Sprintf("%s/sources/%d/chapters", detail, v.Sources[1].ID)
	get := func() string {
		t.Helper()
		w := request(handler, "GET", detail, "", "")
		if w.Code != 200 {
			t.Fatalf("GET = %d: %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	initial := get()
	for _, fields := range []string{
		`"chapter_status":"available","chapters":[{"start_ms":754250,"end_ms":null,"title":null}]`,
		`"chapter_status":"unchecked","chapters":[]`,
	} {
		if !strings.Contains(initial, fields) {
			t.Fatal(initial)
		}
	}
	compact := request(handler, "GET", "/api/v1/videos", "", "")
	if compact.Code != 200 || strings.Contains(compact.Body.String(), "chapter_status") {
		t.Fatal(compact.Body.String())
	}
	assertError(t, request(handler, "POST", detail+"/sources/0/chapters", "", ""), 400, "bad_request")
	assertError(t, request(handler, "POST", detail+"/sources/9999/chapters", "", ""), 404, "video_source_not_found")
	assertError(t, request(handler, "POST", "/api/v1/videos/9999/sources/1/chapters", "", ""), 404, "video_not_found")
	for _, tc := range []struct {
		mode, code string
		status     int
	}{
		{"mismatch", "metadata_fetch_failed", 502},
		{"invalid", "metadata_fetch_failed", 502},
		{"timeout", "metadata_fetch_timeout", 504},
	} {
		modes <- tc.mode
		assertError(t, request(handler, "POST", path, "", ""), tc.status, tc.code)
		if get() != initial {
			t.Fatal("failed refresh changed stored data")
		}
	}
	modes <- "re-add"
	added, err := service.AddVideo(ctx, source.CanonicalURL)
	if err != nil || added.Created || added.Video.Sources[0].Title != source.Title ||
		added.Video.Sources[0].Chapters.State() != video.ChaptersAvailable {
		t.Fatalf("re-add changed source: %+v / %v", added, err)
	}

	modes <- "wait"
	done := make(chan string, 1)
	go func() {
		w := request(handler, "POST", path, "", "")
		done <- fmt.Sprintf("%d %s", w.Code, w.Body.String())
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not start")
	}
	released := false
	defer func() {
		if !released {
			close(release)
			<-done
		}
	}()
	assertError(t, request(handler, "POST", path, "", ""), 409, "chapters_busy")
	assertError(t, request(handler, "DELETE", detail, "", ""), 409, "video_busy")
	if get() != initial {
		t.Fatal("read changed while extracting")
	}
	other := request(handler, "POST", otherPath, "", "")
	if other.Code != 200 {
		t.Fatalf("second source = %d: %s", other.Code, other.Body.String())
	}
	close(release)
	released = true
	if result := <-done; result != "200 {\"chapter_status\":\"none\",\"chapters\":[]}\n" {
		t.Fatal(result)
	}
	want := strings.NewReplacer(
		`"chapter_status":"available","chapters":[{"start_ms":754250,"end_ms":null,"title":null}]`, `"chapter_status":"none","chapters":[]`,
		`"chapter_status":"unchecked"`, `"chapter_status":"none"`,
	).Replace(initial)
	if got := get(); got != want {
		t.Fatalf("unexpected change after successful refresh: %s", got)
	}
}
