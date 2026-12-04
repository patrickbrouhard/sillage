package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrAPIKey signale un identifiant d'intégration absent, expiré ou révoqué.
var ErrAPIKey = errors.New("invalid API key")

// ErrKeyInput signale des métadonnées de création invalides.
var ErrKeyInput = errors.New("invalid API key metadata")

// APIKey décrit une autorisation persistante ; son empreinte reste interne.
type APIKey struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	WritePermissions string     `json:"write_permissions,omitempty"`
	Permission       string     `json:"permission"`
	CreatedAt        time.Time  `json:"created_at"`
	ExpiresAt        *time.Time `json:"expires_at"`
	RevokedAt        *time.Time `json:"revoked_at"`
	Hash             string     `json:"-"`
}

// APIKeyRepository garantit la création sous contrôle transactionnel de la session.
type APIKeyRepository interface {
	CreateKey(context.Context, APIKey, string) error
	ListKeys(context.Context) ([]APIKey, error)
	LookupKey(context.Context, string, time.Time) (APIKey, error)
	RevokeKey(context.Context, string, time.Time) error
	RevokeKeys(context.Context, time.Time) error
	ResetAccess(context.Context, time.Time) error
}

// APIKeys gère les identifiants de lecture indépendamment des connexions Web.
type APIKeys struct {
	repository APIKeyRepository
}

// NewAPIKeys partage la persistance des clés et des sessions administratives.
func NewAPIKeys(repository APIKeyRepository) *APIKeys {
	return &APIKeys{repository: repository}
}

// Create retourne le secret uniquement après validation de la transaction.
func (s *APIKeys) Create(ctx context.Context, sessionHash, name string, expires *time.Time) (APIKey, string, error) {
	return s.CreateScoped(ctx, sessionHash, name, expires, "")
}

// CreateScoped émet les droits explicitement confirmés par le propriétaire.
func (s *APIKeys) CreateScoped(ctx context.Context, sessionHash, name string, expires *time.Time, permissions string) (APIKey, string, error) {
	grants := strings.Fields(permissions)
	for _, grant := range grants {
		if !ValidWritePermission(grant) {
			return APIKey{}, "", ErrKeyInput
		}
	}
	slices.Sort(grants)
	permissions = strings.Join(slices.Compact(grants), " ")
	now := time.Now().UTC()
	if !utf8.ValidString(name) || strings.TrimSpace(name) != name || name == "" || len(name) > 128 || strings.ContainsAny(name, "\r\n\x00") || (expires != nil && !expires.After(now)) {
		return APIKey{}, "", ErrKeyInput
	}
	secret := "sil_" + rand.Text() + rand.Text()
	key := APIKey{ID: rand.Text(), Name: name, Permission: "mcp:read", WritePermissions: permissions, CreatedAt: now, ExpiresAt: expires, Hash: Digest(secret)}
	if err := s.repository.CreateKey(ctx, key, sessionHash); err != nil {
		return APIKey{}, "", err
	}
	return key, secret, nil
}

// List restitue seulement les métadonnées administratives.
func (s *APIKeys) List(ctx context.Context) ([]APIKey, error) { return s.repository.ListKeys(ctx) }

// Check vérifie chaque requête sans cache positif ni prolongation d'expiration.
func (s *APIKeys) Check(ctx context.Context, secret string) error {
	_, err := s.Lookup(ctx, secret)
	return err
}

// Lookup authentifie la clé et restitue ses droits pour la requête courante.
func (s *APIKeys) Lookup(ctx context.Context, secret string) (APIKey, error) {
	if !strings.HasPrefix(secret, "sil_") || len(secret) > 128 || len(secret) < 32 {
		return APIKey{}, ErrAPIKey
	}
	return s.repository.LookupKey(ctx, Digest(secret), time.Now().UTC())
}

// Revoke invalide une clé sans toucher aux sessions Web.
func (s *APIKeys) Revoke(ctx context.Context, id string) error {
	return s.repository.RevokeKey(ctx, id, time.Now().UTC())
}

// RevokeAll invalide les clés présentes au moment de la transaction.
func (s *APIKeys) RevokeAll(ctx context.Context) error {
	return s.repository.RevokeKeys(ctx, time.Now().UTC())
}

// ResetAccess révoque ensemble sessions et intégrations, sans modifier les identités.
func (s *APIKeys) ResetAccess(ctx context.Context) error {
	return s.repository.ResetAccess(ctx, time.Now().UTC())
}

type principalKey struct{}

// WithAPIKey propage uniquement les droits et l'identité non secrète de l'intégration.
func WithAPIKey(ctx context.Context, key APIKey) context.Context {
	return context.WithValue(ctx, principalKey{}, APIKey{ID: key.ID, WritePermissions: key.WritePermissions})
}

// RequestKey retrouve les droits vérifiés par la frontière HTTP.
func RequestKey(ctx context.Context) APIKey {
	key, _ := ctx.Value(principalKey{}).(APIKey)
	return key
}

// Allows vérifie un droit d'écriture exact.
func (key APIKey) Allows(permission string) bool {
	for _, p := range strings.Fields(key.WritePermissions) {
		if p == permission {
			return true
		}
	}
	return false
}

// ValidWritePermission définit la liste fermée des droits accordés par le propriétaire.
func ValidWritePermission(permission string) bool {
	switch permission {
	case "mcp:video:add", "mcp:transcript:ensure", "mcp:tags:add", "mcp:note:create", "mcp:note:replace":
		return true
	default:
		return false
	}
}
