package handlers

import (
	"github.com/patrickbrouhard/sillage/internal/video"
	"time"
)

type videoResponse struct {
	ID        int64                 `json:"id"`
	CreatedAt time.Time             `json:"created_at"`
	Sources   []videoSourceResponse `json:"sources"`
	Tags      []tagResponse         `json:"tags"`
	PersonIDs []video.PersonID      `json:"person_ids"`
}

type videoSourceResponse struct {
	*chapterResponse
	ID           int64                    `json:"id"`
	Provider     string                   `json:"provider"`
	ExternalID   *string                  `json:"external_id"`
	CanonicalURL *string                  `json:"canonical_url"`
	Title        string                   `json:"title"`
	Description  *string                  `json:"description"`
	Publisher    *sourcePublisherResponse `json:"publisher"`
	DurationMS   *int64                   `json:"duration_ms"`
	ThumbnailURL *string                  `json:"thumbnail_url"`
}

type sourcePublisherResponse struct {
	ID   video.PublisherID `json:"id"`
	Name *string           `json:"name"`
}

type videoListResponse struct {
	Videos []videoResponse `json:"videos"`
}

func toVideoResponse(v video.Video, detailed bool) videoResponse {
	result := videoResponse{ID: int64(v.ID), CreatedAt: v.CreatedAt.UTC(), Sources: make([]videoSourceResponse, 0, len(v.Sources))}
	result.Tags = toTagResponses(v.Tags)
	result.PersonIDs = append([]video.PersonID{}, v.PersonIDs...)
	for _, s := range v.Sources {
		var publisher *sourcePublisherResponse
		if s.Publisher != nil {
			publisher = &sourcePublisherResponse{ID: s.Publisher.ID, Name: optionalText(s.Publisher.Name)}
		}
		source := videoSourceResponse{
			ID: int64(s.ID), Provider: s.Provider, ExternalID: optionalText(s.ExternalID),
			CanonicalURL: optionalText(s.CanonicalURL), Title: s.Title,
			Description: optionalText(s.Description), Publisher: publisher,
			DurationMS: s.DurationMS, ThumbnailURL: optionalText(s.ThumbnailURL),
		}
		if detailed {
			chapters := toChapterResponse(s.Chapters)
			source.chapterResponse = &chapters
		}
		result.Sources = append(result.Sources, source)
	}
	return result
}

// optionalText adapte la convention métier « chaîne vide = absente » au JSON nullable.
func optionalText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
