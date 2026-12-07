package video

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ChapterStatus décrit le dernier résultat exploitable d'une extraction.
type ChapterStatus string

const (
	// ChaptersUnchecked désigne une source sans résultat exploitable.
	ChaptersUnchecked ChapterStatus = "unchecked"
	// ChaptersNone confirme qu'une extraction valide n'a fourni aucun chapitre.
	ChaptersNone ChapterStatus = "none"
	// ChaptersAvailable indique qu'une liste ordonnée est disponible.
	ChaptersAvailable ChapterStatus = "available"
)

// Chapter délimite un intervalle sur la timeline de sa source.
type Chapter struct {
	StartMS int64
	EndMS   *int64
	Title   *string
}

// ChapterSet contient le résultat publié pour une source. Sa valeur zéro est unchecked.
type ChapterSet struct {
	Status ChapterStatus
	Items  []Chapter
}

// State rend explicite l'absence de résultat, même pour une source construite sans chapitrage.
func (set ChapterSet) State() ChapterStatus {
	if set.Status == "" {
		return ChaptersUnchecked
	}
	return set.Status
}

// ErrChaptersBusy indique qu'une extraction est déjà en cours pour la source.
var ErrChaptersBusy = errors.New("chapter acquisition already running")

// ChapterRepository permet de lire la source et de remplacer atomiquement ses chapitres.
type ChapterRepository interface {
	// Get retrouve le parent et les sources rattachées.
	Get(context.Context, VideoID) (Video, error)
	// ReplaceChapters publie le résultat complet pour le couple vidéo et source demandé.
	ReplaceChapters(context.Context, VideoID, VideoSourceID, ChapterSet) error
}

// ChapterService coordonne les actualisations explicites de chapitres.
type ChapterService struct {
	repository ChapterRepository
	provider   MetadataProvider
	activity   *Activity
	running    sync.Map
}

// NewChapterService partage la réservation de la vidéo avec les autres usages.
func NewChapterService(repository ChapterRepository, provider MetadataProvider, activity *Activity) *ChapterService {
	return &ChapterService{repository: repository, provider: provider, activity: activity}
}

// Refresh acquiert puis publie uniquement les chapitres de la source demandée.
func (s *ChapterService) Refresh(ctx context.Context, videoID VideoID, sourceID VideoSourceID) (ChapterSet, error) {
	if videoID <= 0 || sourceID <= 0 {
		return ChapterSet{}, ErrInvalidInput
	}
	release, err := s.activity.Use(videoID)
	if err != nil {
		return ChapterSet{}, err
	}
	defer release()
	v, err := s.repository.Get(ctx, videoID)
	if err != nil {
		return ChapterSet{}, err
	}
	for _, source := range v.Sources {
		if source.ID == sourceID {
			return s.refreshSource(ctx, source)
		}
	}
	return ChapterSet{}, ErrVideoSourceNotFound
}

// refreshSource garde la réservation jusqu'à la fin de la publication, sans verrou SQL pendant l'extraction.
func (s *ChapterService) refreshSource(ctx context.Context, source VideoSource) (ChapterSet, error) {
	if _, busy := s.running.LoadOrStore(source.ID, struct{}{}); busy {
		return ChapterSet{}, ErrChaptersBusy
	}
	defer s.running.Delete(source.ID)

	if source.CanonicalURL == "" || source.ExternalID == "" {
		return ChapterSet{}, fmt.Errorf("%w: source has no external identity or URL", ErrMetadataFetchFailed)
	}
	extracted, err := s.provider.Extract(ctx, source.CanonicalURL)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			return ChapterSet{}, fmt.Errorf("%w: stored source URL refused", ErrMetadataFetchFailed)
		}
		return ChapterSet{}, err
	}
	if extracted.Provider != source.Provider || extracted.ExternalID != source.ExternalID {
		return ChapterSet{}, fmt.Errorf("%w: source identity mismatch", ErrMetadataFetchFailed)
	}
	set := extracted.Chapters
	if set.State() == ChaptersUnchecked {
		return ChapterSet{}, fmt.Errorf("%w: invalid chapter metadata", ErrMetadataFetchFailed)
	}
	if err := s.repository.ReplaceChapters(ctx, source.VideoID, source.ID, set); err != nil {
		return ChapterSet{}, err
	}
	return set, nil
}
