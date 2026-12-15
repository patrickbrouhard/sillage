package video

import (
	"context"
	"strings"
	"unicode/utf8"
)

// CatalogPageSize borne les résultats de découverte des catalogues.
const CatalogPageSize = 50

// MaxCatalogPage borne les offsets sans perte de précision pour les clients JSON.
const MaxCatalogPage = (1<<53 - 1) / CatalogPageSize

// MaxCatalogQueryRunes borne la saisie après retrait des blancs périphériques.
const MaxCatalogQueryRunes = 200

// CatalogPage retourne les entrées et leur total dans un même instantané.
type CatalogPage[T any] struct {
	Items  []T
	Number int64
	Total  int64
}

// HasMore indique qu'une page suivante contient des entrées.
func (p CatalogPage[T]) HasMore() bool { return p.Number*CatalogPageSize < p.Total }

// TagDiscovery décrit un tag et son nombre d'associations directes à des vidéos.
type TagDiscovery struct {
	Tag
	VideoCount int64
}

// PublisherDiscovery décrit un compte et le nombre de vidéos distinctes associées.
type PublisherDiscovery struct {
	Publisher
	VideoCount int64
}

// TagDiscoveryRepository permet une lecture ciblée du catalogue de tags.
type TagDiscoveryRepository interface {
	DiscoverTags(context.Context, string, int64) (CatalogPage[TagDiscovery], error)
}

// PublisherDiscoveryRepository permet une lecture ciblée du catalogue des publishers.
type PublisherDiscoveryRepository interface {
	DiscoverPublishers(context.Context, string, string, int64) (CatalogPage[PublisherDiscovery], error)
}

// DiscoveryService partage la validation des deux catalogues de consultation.
type DiscoveryService struct {
	tags       TagDiscoveryRepository
	publishers PublisherDiscoveryRepository
}

// NewDiscoveryService assemble les ports de lecture seuls des catalogues existants.
func NewDiscoveryService(tags TagDiscoveryRepository, publishers PublisherDiscoveryRepository) *DiscoveryService {
	return &DiscoveryService{tags: tags, publishers: publishers}
}

// DiscoverTags recherche dans la même représentation Unicode que l'identité des tags.
func (s *DiscoveryService) DiscoverTags(ctx context.Context, query string, page int64) (CatalogPage[TagDiscovery], error) {
	query, page, err := catalogParameters(query, page)
	if err != nil {
		return CatalogPage[TagDiscovery]{}, err
	}
	return s.tags.DiscoverTags(ctx, CanonicalName(query), page)
}

// DiscoverPublishers cherche les noms sans casse et les identifiants externes littéralement.
func (s *DiscoveryService) DiscoverPublishers(ctx context.Context, query string, page int64) (CatalogPage[PublisherDiscovery], error) {
	query, page, err := catalogParameters(query, page)
	if err != nil {
		return CatalogPage[PublisherDiscovery]{}, err
	}
	return s.publishers.DiscoverPublishers(ctx, query, CanonicalName(query), page)
}

// catalogParameters applique les limites à la saisie utilisateur, avant repli Unicode.
func catalogParameters(query string, page int64) (string, int64, error) {
	query = strings.TrimSpace(query)
	if page == 0 {
		page = 1
	}
	if page < 1 || page > MaxCatalogPage || !utf8.ValidString(query) || utf8.RuneCountInString(query) > MaxCatalogQueryRunes {
		return "", 0, ErrInvalidInput
	}
	return query, page, nil
}
