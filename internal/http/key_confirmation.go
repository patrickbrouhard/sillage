package http

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/patrickbrouhard/sillage/internal/auth"
)

// readKeyCommand impose un objet JSON borné sans champs supplémentaires.
func readKeyCommand(w http.ResponseWriter, r *http.Request, target any) bool {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		authError(w, r, 415, "invalid_content_type")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		authError(w, r, 400, "invalid_key")
		return false
	}
	return true
}

// confirmKey fige les droits, le nom et l'expiration pendant la preuve d'identité.
func (h *AuthHandler) confirmKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		keyDraft
		Method   string `json:"method"`
		Password string `json:"password"`
	}
	if !readKeyCommand(w, r, &in) {
		return
	}
	slices.Sort(in.Permissions)
	in.Permissions = slices.Compact(in.Permissions)
	if len(in.Permissions) == 0 || len(in.Permissions) > 5 {
		authError(w, r, 400, "invalid_key")
		return
	}
	for _, p := range in.Permissions {
		if !auth.ValidWritePermission(p) {
			authError(w, r, 400, "invalid_key")
			return
		}
	}
	if in.Method == "oidc" && in.Password == "" {
		h.startExternal(w, r, &in.keyDraft)
		return
	}
	if in.Method != "local" {
		authError(w, r, 400, "invalid_method")
		return
	}
	if !h.limiter.Allow() {
		authError(w, r, 429, "login_limited")
		return
	}
	select {
	case h.hashing <- struct{}{}:
		defer func() { <-h.hashing }()
	default:
		authError(w, r, 429, "login_limited")
		return
	}
	if err := h.service.ConfirmPassword(r.Context(), in.Password); err != nil {
		authError(w, r, 403, "confirmation_failed")
		return
	}
	h.flowMu.Lock()
	defer h.flowMu.Unlock()
	now := time.Now()
	for id, flow := range h.flows {
		if now.After(flow.expires) {
			delete(h.flows, id)
		}
	}
	if len(h.flows) >= 1024 {
		authError(w, r, 429, "login_limited")
		return
	}
	id := rand.Text()
	h.flows[id] = &oidcFlow{previous: cookieValue(r, h.cookieName), draft: &in.keyDraft, expires: now.Add(10 * time.Minute), confirmed: true, used: true}
	authJSON(w, map[string]string{"confirmation": id})
}

// issueConfirmedKey consomme une seule fois les paramètres déjà confirmés.
// L'insertion revérifie la session en transaction, même après une déconnexion concurrente.
func (h *AuthHandler) issueConfirmedKey(w http.ResponseWriter, r *http.Request, sessionHash string) {
	var input struct {
		Confirmation string `json:"confirmation"`
	}
	if !readKeyCommand(w, r, &input) {
		return
	}
	h.flowMu.Lock()
	flow := h.flows[input.Confirmation]
	if r.URL.Path == "/api/v1/api-keys/cancel-confirmation" {
		if flow != nil && flow.draft != nil && auth.Digest(flow.previous) == sessionHash {
			delete(h.flows, input.Confirmation)
		}
		h.flowMu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if flow == nil || flow.draft == nil || !flow.confirmed || time.Now().After(flow.expires) || auth.Digest(flow.previous) != sessionHash {
		h.flowMu.Unlock()
		authError(w, r, 403, "confirmation_required")
		return
	}
	delete(h.flows, input.Confirmation)
	h.flowMu.Unlock()
	draft := flow.draft
	key, secret, err := h.keys.CreateScoped(r.Context(), sessionHash, draft.Name, draft.Expires, strings.Join(draft.Permissions, " "))
	if err != nil {
		authError(w, r, 400, "key_not_issued")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	authJSON(w, struct {
		Key    auth.APIKey `json:"key"`
		Secret string      `json:"secret"`
	}{key, secret})
}
