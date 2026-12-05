package ytdlp

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/patrickbrouhard/sillage/internal/video"
)

func TestRealChapterFixturesThroughOneProcess(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		state   video.ChapterStatus
		count   int
	}{
		{"with", video.ChaptersAvailable, 5},
		{"without", video.ChaptersNone, 0},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			fixture, err := filepath.Abs("../../../testdata/metadata/youtube-chapters-" + tc.fixture + ".json")
			if err != nil {
				t.Fatal(err)
			}
			calls := filepath.Join(t.TempDir(), "calls")
			t.Setenv("CHAPTER_FIXTURE", fixture)
			t.Setenv("CHAPTER_CALLS", calls)
			client := Client{Binary: writeExecutable(t, "echo called >> \"$CHAPTER_CALLS\"\ncat \"$CHAPTER_FIXTURE\"\n")}
			source, err := client.Extract(context.Background(), "https://youtu.be/example")
			if err != nil || source.Chapters.State() != tc.state || len(source.Chapters.Items) != tc.count {
				t.Fatalf("source = %+v, error = %v", source, err)
			}
			data, err := os.ReadFile(calls)
			if err != nil || string(data) != "called\n" {
				t.Fatalf("calls = %q, error = %v", data, err)
			}
		})
	}
}

func TestSyntheticChapterNormalization(t *testing.T) {
	end := int64(754250)
	title := "Introduction"
	for _, tc := range []struct {
		name, fields string
		status       video.ChapterStatus
		items        []video.Chapter
	}{
		{"absent", "", video.ChaptersNone, nil},
		{"null", `,"chapters":null`, video.ChaptersNone, nil},
		{"empty", `,"chapters":[]`, video.ChaptersNone, nil},
		{"known duration", `,"duration":754.25,"chapters":[{"start_time":0,"title":"Introduction"},{"start_time":17.2346,"title":" \t "} ]`,
			video.ChaptersAvailable, []video.Chapter{{StartMS: 0, EndMS: new(int64(17235)), Title: &title}, {StartMS: 17235, EndMS: &end}}},
		{"gap and unknown end", `,"chapters":[{"start_time":0,"end_time":1.5},{"start_time":754.25}]`,
			video.ChaptersAvailable, []video.Chapter{{StartMS: 0, EndMS: new(int64(1500))}, {StartMS: end}}},
		{"wrong type", `,"chapters":{}`, video.ChaptersUnchecked, nil},
		{"malformed title", `,"chapters":[{"start_time":0,"title":false}]`, video.ChaptersUnchecked, nil},
		{"missing start", `,"chapters":[{"end_time":5}]`, video.ChaptersUnchecked, nil},
		{"negative", `,"chapters":[{"start_time":-0.00001}]`, video.ChaptersUnchecked, nil},
		{"unsorted", `,"chapters":[{"start_time":2},{"start_time":1}]`, video.ChaptersUnchecked, nil},
		{"rounded duplicate", `,"chapters":[{"start_time":0},{"start_time":0.0004}]`, video.ChaptersUnchecked, nil},
		{"rounded empty interval", `,"chapters":[{"start_time":2,"end_time":2.0001}]`, video.ChaptersUnchecked, nil},
		{"overlap before rounding", `,"chapters":[{"start_time":0,"end_time":2.0001},{"start_time":2}]`, video.ChaptersUnchecked, nil},
		{"out of range", `,"chapters":[{"start_time":1e40}]`, video.ChaptersUnchecked, nil},
		{"beyond duration", `,"duration":5,"chapters":[{"start_time":1,"end_time":6}]`, video.ChaptersUnchecked, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, err := parseMetadata([]byte(`{"extractor_key":"Youtube","id":"abc","title":"Valid"` + tc.fields + "}"))
			if err != nil || source.Title != "Valid" || source.Chapters.State() != tc.status || !reflect.DeepEqual(source.Chapters.Items, tc.items) {
				t.Fatalf("source = %+v / %+v, error = %v", source, source.Chapters, err)
			}
		})
	}
}
