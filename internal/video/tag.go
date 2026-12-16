package video

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// TagID identifie une entrée du catalogue partagé.
type TagID int64

// Tag conserve le nom d'affichage courant, indépendamment de son identité Unicode.
type Tag struct {
	ID   TagID
	Name string
}

// TagCatalogEntry compte les associations directes, sans héritage entre entités.
type TagCatalogEntry struct {
	Tag
	VideoCount     int64
	PublisherCount int64
	PersonCount    int64
}

// ErrTagNotFound indique un tag absent lors du renommage.
var ErrTagNotFound = errors.New("tag not found")

// ErrTagConflict indique une identité déjà portée par un autre tag.
var ErrTagConflict = errors.New("tag identity already exists")

// MaxTagNameRunes borne chaque nom après suppression des espaces aux extrémités.
const MaxTagNameRunes = 200

// TagName transporte un nom validé et sa clé d'identité canonique.
type TagName struct {
	Name string
	Key  string
}

// NormalizeTagName conserve l'affichage et calcule une identité NFC sans casse.
// Le repli Unicode complet est indépendant de la locale, sans NFKC ni suppression d'accents.
func NormalizeTagName(name string) (TagName, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || name == "" || utf8.RuneCountInString(name) > MaxTagNameRunes {
		return TagName{}, ErrInvalidInput
	}
	return TagName{Name: name, Key: CanonicalName(name)}, nil
}

// CanonicalName replie la casse en NFC en préservant les accents et la compatibilité des caractères.
func CanonicalName(name string) string {
	// Le repli peut décomposer des caractères : rétablir NFC après celui-ci.
	return norm.NFC.String(cases.Fold().String(norm.NFC.String(name)))
}

// TagRepository garantit l'unicité et l'atomicité des associations en persistance.
type TagRepository interface {
	// List retourne tous les tags, même inutilisés, par ID croissant.
	List(context.Context) ([]Tag, error)
	// Catalog restitue les associations directes de chaque entrée, même inutilisée.
	Catalog(context.Context) ([]TagCatalogEntry, error)
	// Rename conserve l'ID et refuse toute collision avec une autre entrée.
	Rename(context.Context, TagID, TagName) (Tag, error)
	// Delete supprime atomiquement le tag et tous ses liens, même ajoutés récemment.
	Delete(context.Context, TagID) error
	// Add vérifie la vidéo et crée tags et associations dans une opération atomique.
	// Les noms sont validés ; le résultat contient tous les tags associés par ID croissant.
	Add(context.Context, VideoID, []TagName) ([]Tag, error)
	// Remove vérifie la vidéo puis retire seulement l'association, même déjà absente.
	Remove(context.Context, VideoID, TagID) error
}

// TagService porte les opérations locales de classement des vidéos.
type TagService struct{ repository TagRepository }

// NewTagService assemble le port de persistance des tags.
func NewTagService(repository TagRepository) *TagService { return &TagService{repository: repository} }

// List retourne le catalogue, y compris les tags inutilisés.
func (s *TagService) List(ctx context.Context) ([]Tag, error) { return s.repository.List(ctx) }

// Catalog expose les compteurs du catalogue sans modifier les tags embarqués.
func (s *TagService) Catalog(ctx context.Context) ([]TagCatalogEntry, error) {
	return s.repository.Catalog(ctx)
}

// Rename partage la normalisation des ajouts ; la dernière écriture réussie prévaut.
func (s *TagService) Rename(ctx context.Context, id TagID, name string) (Tag, error) {
	if id <= 0 {
		return Tag{}, ErrInvalidInput
	}
	value, err := NormalizeTagName(name)
	if err != nil {
		return Tag{}, err
	}
	return s.repository.Rename(ctx, id, value)
}

// Delete est idempotent et conserve les entités précédemment associées.
func (s *TagService) Delete(ctx context.Context, id TagID) error {
	if id <= 0 {
		return ErrInvalidInput
	}
	return s.repository.Delete(ctx, id)
}

// Add valide tout le lot avant écriture ; un lot vide est refusé.
func (s *TagService) Add(ctx context.Context, id VideoID, names []string) ([]Tag, error) {
	if id <= 0 {
		return nil, ErrInvalidInput
	}
	normalized, err := NormalizeTagNames(names)
	if err != nil {
		return nil, err
	}
	return s.repository.Add(ctx, id, normalized)
}

// NormalizeTagNames valide et déduplique le lot entier avant toute écriture.
// La même identité est utilisée pour les vidéos, publishers et personnes.
func NormalizeTagNames(names []string) ([]TagName, error) {
	if len(names) == 0 {
		return nil, ErrInvalidInput
	}
	normalized := make([]TagName, 0, len(names))
	seen := make(map[string]bool)
	for _, name := range names {
		value, err := NormalizeTagName(name)
		if err != nil {
			return nil, err
		}
		// Le premier nom du lot fournit l'affichage si le tag n'existe pas encore.
		if !seen[value.Key] {
			normalized = append(normalized, value)
			seen[value.Key] = true
		}
	}
	return normalized, nil
}

// Remove est idempotent pour une vidéo existante, sans supprimer le tag partagé.
func (s *TagService) Remove(ctx context.Context, id VideoID, tagID TagID) error {
	if id <= 0 || tagID <= 0 {
		return ErrInvalidInput
	}
	return s.repository.Remove(ctx, id, tagID)
}
