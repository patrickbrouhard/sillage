// Package library définit la consultation paginée de la bibliothèque.
package library

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/patrickbrouhard/sillage/internal/video"
)

const (
	// PageSize fixe la taille des pages dans les deux interfaces.
	PageSize = 24
	// MaxPage permet d'exprimer les offsets exactement sur les clients JSON usuels.
	MaxPage = (1<<53 - 1) / PageSize
	// MaxTags borne le nombre de critères fournis, avant déduplication.
	MaxTags = 32
)

// Sort désigne l'ordre de présentation des vidéos.
type Sort string

// Les valeurs publiées par REST et MCP définissent le même ordre de consultation.
const (
	Newest       Sort = "newest"
	Oldest       Sort = "oldest"
	TitleAsc     Sort = "title_asc"
	TitleDesc    Sort = "title_desc"
	DurationAsc  Sort = "duration_asc"
	DurationDesc Sort = "duration_desc"
)

// Query contient les critères directs et les indicateurs facultatifs.
type Query struct {
	TagIDs        []video.TagID
	PublisherID   *video.PublisherID
	HasMedia      *bool
	HasTranscript *bool
	HasNote       *bool
	Sort          Sort
	Page          int64
}

// Page transporte les résultats et le total calculés sur le même instantané.
type Page struct {
	Items  []Item
	Number int64
	Total  int64
}

// HasMore indique qu'une page suivante contient des résultats.
func (p Page) HasMore() bool { return p.Number*PageSize < p.Total }

// Item résume la vidéo et ses relations utiles à la consultation.
type Item struct {
	ID            video.VideoID
	CreatedAt     time.Time
	Sources       []Source
	Tags          []video.Tag
	HasMedia      bool
	HasTranscript bool
	HasNote       bool
}

// Source indique sa provenance et les contenus enregistrés qui lui sont rattachés.
type Source struct {
	ID            video.VideoSourceID
	Provider      string
	Title         string
	DurationMS    *int64
	ThumbnailURL  *string
	Publisher     *video.Publisher
	HasMedia      bool
	HasTranscript bool
}

// Repository lit la page et ses relations sous un instantané cohérent.
type Repository interface {
	Browse(context.Context, Query) (Page, error)
}

// Service partage les règles de consultation entre les interfaces.
type Service struct{ repository Repository }

// NewService assemble le port de lecture spécialisé.
func NewService(repository Repository) *Service { return &Service{repository: repository} }

// Browse valide les critères et normalise les valeurs omises.
func (s *Service) Browse(ctx context.Context, q Query) (Page, error) {
	if q.Page == 0 {
		q.Page = 1
	}
	if q.Page < 1 || q.Page > MaxPage {
		return Page{}, fmt.Errorf("invalid page: %w", video.ErrInvalidInput)
	}
	if q.Sort == "" {
		q.Sort = Newest
	}
	switch q.Sort {
	case Newest, Oldest, TitleAsc, TitleDesc, DurationAsc, DurationDesc:
	default:
		return Page{}, fmt.Errorf("invalid sort: %w", video.ErrInvalidInput)
	}
	if q.PublisherID != nil && *q.PublisherID <= 0 {
		return Page{}, fmt.Errorf("invalid publisher_id: %w", video.ErrInvalidInput)
	}
	if len(q.TagIDs) > MaxTags || slices.ContainsFunc(q.TagIDs, func(id video.TagID) bool { return id <= 0 }) {
		return Page{}, fmt.Errorf("invalid tag_id: %w", video.ErrInvalidInput)
	}
	// Copier les critères pour conserver les arguments de l'appelant, même en cas de réutilisation.
	q.TagIDs = slices.Clone(q.TagIDs)
	slices.Sort(q.TagIDs)
	q.TagIDs = slices.Compact(q.TagIDs)
	return s.repository.Browse(ctx, q)
}
