package ytdlp

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/patrickbrouhard/sillage/internal/video"
)

type chapterMetadata struct {
	Start *float64 `json:"start_time"`
	End   *float64 `json:"end_time"`
	Title *string  `json:"title"`
}

// parseChapters isole les erreurs de l'extracteur du reste des métadonnées.
func parseChapters(data json.RawMessage, durationMS *int64) video.ChapterSet {
	var raw []chapterMetadata
	if len(data) > 0 && json.Unmarshal(data, &raw) != nil {
		return video.ChapterSet{}
	}
	if len(raw) == 0 {
		return video.ChapterSet{Status: video.ChaptersNone}
	}

	items := make([]video.Chapter, len(raw))
	for i, entry := range raw {
		start, valid := chapterMilliseconds(entry.Start)
		if !valid || (i > 0 && start <= items[i-1].StartMS) {
			return video.ChapterSet{}
		}
		items[i].StartMS = start
		if entry.Title != nil && strings.TrimSpace(*entry.Title) != "" {
			items[i].Title = entry.Title
		}
	}
	for i, entry := range raw {
		// Une fin explicite doit respecter l'intervalle avant et après arrondi.
		boundary := durationMS
		if i+1 < len(items) {
			boundary = &items[i+1].StartMS
		}
		end := boundary
		if entry.End != nil {
			ms, valid := chapterMilliseconds(entry.End)
			if !valid || (i+1 < len(raw) && *entry.End > *raw[i+1].Start) ||
				(boundary != nil && ms > *boundary) {
				return video.ChapterSet{}
			}
			end = &ms
		}
		if end != nil && (*end <= items[i].StartMS || (durationMS != nil && *end > *durationMS)) {
			return video.ChapterSet{}
		}
		items[i].EndMS = end
	}
	return video.ChapterSet{Status: video.ChaptersAvailable, Items: items}
}

// chapterMilliseconds garantit un entier exact aussi dans le navigateur et dans l'URI canonique.
func chapterMilliseconds(seconds *float64) (int64, bool) {
	if seconds == nil || *seconds < 0 {
		return 0, false
	}
	ms := math.Round(*seconds * 1000)
	if math.IsNaN(ms) || ms >= math.Exp2(53) {
		return 0, false
	}
	return int64(ms), true
}
