package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/patrickbrouhard/sillage/internal/video"
)

// ChapterService fournit la mutation de chapitrage à la frontière Web.
type ChapterService interface {
	// Refresh remplace le résultat acquis pour cette source uniquement.
	Refresh(context.Context, video.VideoID, video.VideoSourceID) (video.ChapterSet, error)
}

type chapterResponse struct {
	Status video.ChapterStatus   `json:"chapter_status"`
	Items  []chapterItemResponse `json:"chapters"`
}

type chapterItemResponse struct {
	StartMS int64   `json:"start_ms"`
	EndMS   *int64  `json:"end_ms"`
	Title   *string `json:"title"`
}

func toChapterResponse(set video.ChapterSet) chapterResponse {
	out := chapterResponse{Status: set.State(), Items: make([]chapterItemResponse, 0, len(set.Items))}
	for _, item := range set.Items {
		out.Items = append(out.Items, chapterItemResponse(item))
	}
	return out
}

// RefreshChapters acquiert les chapitres à partir des seuls identifiants Sillage.
func RefreshChapters(service ChapterService, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		videoID, sourceID, ok := videoSourceIDs(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		set, err := service.Refresh(ctx, videoID, sourceID)
		switch {
		case err == nil:
			writeJSON(w, r, http.StatusOK, toChapterResponse(set))
		case errors.Is(err, video.ErrVideoSourceNotFound):
			writeError(w, r, 404, "video_source_not_found", "video source not found")
		case errors.Is(err, video.ErrChaptersBusy):
			writeError(w, r, 409, "chapters_busy", "chapter acquisition already running")
		case errors.Is(err, video.ErrBusy):
			writeError(w, r, 409, "video_busy", "video is being deleted")
		default:
			respondError(w, r, err)
		}
	}
}
