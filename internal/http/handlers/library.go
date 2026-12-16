package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/patrickbrouhard/sillage/internal/http/requestlog"
	"github.com/patrickbrouhard/sillage/internal/library"
	"github.com/patrickbrouhard/sillage/internal/video"
)

// LibraryService expose la consultation commune aux interfaces.
type LibraryService interface {
	Browse(context.Context, library.Query) (library.Page, error)
}

// BrowseLibrary adapte les paramètres REST sans modifier la route historique.
func BrowseLibrary(service LibraryService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		requestlog.Route(r, "/api/v1/library")
		query, err := libraryParameters(r.URL.RawQuery)
		if err != nil {
			writeError(w, r, 400, "bad_request", err.Error())
			return
		}
		page, err := service.Browse(r.Context(), query)
		if err != nil {
			if errors.Is(err, video.ErrInvalidInput) {
				writeError(w, r, 400, "bad_request", err.Error())
			} else {
				respondError(w, r, err)
			}
			return
		}
		writeJSON(w, r, 200, libraryResponse(page))
	}
}

// libraryParameters valide strictement la forme des valeurs fournies.
func libraryParameters(raw string) (library.Query, error) {
	var query library.Query
	if len(raw) > 4096 {
		return query, fmt.Errorf("library parameters exceed 4096 bytes")
	}
	params, err := url.ParseQuery(raw)
	if err != nil {
		return query, fmt.Errorf("invalid library parameters")
	}
	for key, values := range params {
		invalid := fmt.Errorf("invalid library parameter %q", key)
		if key != "tag_id" && len(values) != 1 {
			return query, invalid
		}
		switch key {
		case "tag_id":
			if len(values) > library.MaxTags {
				return query, invalid
			}
			for _, value := range values {
				id, ok := libraryPositiveInteger(value)
				if !ok {
					return query, invalid
				}
				query.TagIDs = append(query.TagIDs, video.TagID(id))
			}
		case "publisher_id", "page":
			id, ok := libraryPositiveInteger(values[0])
			if !ok {
				return query, invalid
			}
			if key == "publisher_id" {
				publisher := video.PublisherID(id)
				query.PublisherID = &publisher
			} else {
				query.Page = id
			}
		case "sort":
			if values[0] == "" {
				return query, invalid
			}
			query.Sort = library.Sort(values[0])
		case "has_media", "has_transcript", "has_note":
			if values[0] != "true" && values[0] != "false" {
				return query, invalid
			}
			has := values[0] == "true"
			switch key {
			case "has_media":
				query.HasMedia = &has
			case "has_transcript":
				query.HasTranscript = &has
			case "has_note":
				query.HasNote = &has
			}
		default:
			return query, fmt.Errorf("unknown library parameter")
		}
	}
	return query, nil
}

func libraryPositiveInteger(value string) (int64, bool) {
	if strings.ContainsFunc(value, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0, false
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

type libraryPublisherResponse struct {
	ID         video.PublisherID `json:"id"`
	Provider   string            `json:"provider"`
	ExternalID string            `json:"external_id"`
	Name       *string           `json:"name"`
}

type librarySourceResponse struct {
	ID           video.VideoSourceID       `json:"id"`
	Provider     string                    `json:"provider"`
	Title        string                    `json:"title"`
	DurationMS   *int64                    `json:"duration_ms"`
	ThumbnailURL *string                   `json:"thumbnail_url"`
	Publisher    *libraryPublisherResponse `json:"publisher"`
}

type libraryItemResponse struct {
	ID            video.VideoID           `json:"id"`
	CreatedAt     time.Time               `json:"created_at"`
	Sources       []librarySourceResponse `json:"sources"`
	Tags          []tagResponse           `json:"tags"`
	HasMedia      bool                    `json:"has_media"`
	HasTranscript bool                    `json:"has_transcript"`
	HasNote       bool                    `json:"has_note"`
}

func libraryResponse(page library.Page) any {
	items := make([]libraryItemResponse, 0, len(page.Items))
	for _, item := range page.Items {
		out := libraryItemResponse{
			ID: item.ID, CreatedAt: item.CreatedAt.UTC(),
			Sources:  make([]librarySourceResponse, 0, len(item.Sources)),
			Tags:     make([]tagResponse, 0, len(item.Tags)),
			HasMedia: item.HasMedia, HasTranscript: item.HasTranscript, HasNote: item.HasNote,
		}
		for _, tag := range item.Tags {
			out.Tags = append(out.Tags, tagResponse{ID: tag.ID, Name: tag.Name})
		}
		for _, src := range item.Sources {
			var publisher *libraryPublisherResponse
			if src.Publisher != nil {
				p := src.Publisher
				publisher = &libraryPublisherResponse{ID: p.ID, Provider: p.Provider, ExternalID: p.ExternalID, Name: optionalText(p.Name)}
			}
			out.Sources = append(out.Sources, librarySourceResponse{
				ID: src.ID, Provider: src.Provider, Title: src.Title, DurationMS: src.DurationMS,
				ThumbnailURL: src.ThumbnailURL, Publisher: publisher,
			})
		}
		items = append(items, out)
	}
	return struct {
		Items    []libraryItemResponse `json:"items"`
		Page     int64                 `json:"page"`
		PageSize int                   `json:"page_size"`
		Total    int64                 `json:"total"`
		HasMore  bool                  `json:"has_more"`
	}{items, page.Number, library.PageSize, page.Total, page.HasMore()}
}
