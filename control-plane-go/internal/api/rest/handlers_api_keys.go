package rest

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type apiKeyRequest struct {
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	OrganizationID string     `json:"organization_id"`
	ExpiresAt      *time.Time `json:"expires_at"`
}

var errInvalidAPIKeyRequest = errors.New("invalid key name, organization or expiration")

func (api *API) issueAPIKey(ctx context.Context, user *database.User, req apiKeyRequest) (*database.APIKey, error) {
	org, err := uuid.Parse(req.OrganizationID)
	name := strings.TrimSpace(req.Name)
	if err != nil || name == "" || utf8.RuneCountInString(name) > 255 ||
		(req.ExpiresAt != nil && !req.ExpiresAt.After(time.Now())) {
		return nil, errInvalidAPIKeyRequest
	}
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return nil, err
	}
	orgID := org.String()
	key := &database.APIKey{
		TenantID: user.TenantID, OrganizationID: &orgID, CreatedBy: user.ID,
		Name: name, Description: req.Description, ExpiresAt: req.ExpiresAt,
		Key: "ak_" + base64.RawURLEncoding.EncodeToString(bytes[:]), Status: "active",
	}
	if err := api.db.CreateAPIKey(ctx, key, readViewerID(user)); err != nil {
		return nil, err
	}
	return key, nil
}

func (api *API) listAPIKeys(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	keys, err := api.db.ListAPIKeys(r.Context(), user.TenantID, readViewerID(user))
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to list API keys")
		return
	}
	respondJSON(w, http.StatusOK, keys)
}

func (api *API) createAPIKey(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var request apiKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	key, err := api.issueAPIKey(r.Context(), auth.GetUserFromContext(r.Context()), request)
	if err != nil {
		writeAPIKeyError(w, err)
		return
	}
	respondJSON(w, http.StatusCreated, key)
}

func (api *API) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid form")
		return
	}
	request := apiKeyRequest{
		Name: r.PostForm.Get("name"), Description: r.PostForm.Get("description"),
		OrganizationID: r.PostForm.Get("organization_id"),
	}
	if expires := r.PostForm.Get("expires_at"); expires != "" {
		value, err := time.Parse("2006-01-02T15:04", expires)
		if err != nil {
			writeAPIKeyError(w, errInvalidAPIKeyRequest)
			return
		}
		request.ExpiresAt = &value
	}
	user := auth.GetUserFromContext(r.Context())
	key, err := api.issueAPIKey(r.Context(), user, request)
	if err != nil {
		writeAPIKeyError(w, err)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	api.renderTemplate(w, "api-key-created", map[string]any{
		"PageTitle": "API key created", "Active": "settings", "User": user, "IssuedKey": key.Key,
	})
}

func writeAPIKeyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errInvalidAPIKeyRequest):
		respondError(w, http.StatusBadRequest, "Enter a key name, organization and valid expiration")
	case errors.Is(err, pgx.ErrNoRows):
		respondError(w, http.StatusNotFound, "Organization not found")
	default:
		respondError(w, http.StatusInternalServerError, "Failed to create API key")
	}
}

func (api *API) revokeAPIKey(w http.ResponseWriter, r *http.Request) {
	if api.revokeAPIKeyInTenant(w, r) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (api *API) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	if api.revokeAPIKeyInTenant(w, r) {
		http.Redirect(w, r, "/settings?success=apikey_revoked#apikeys", http.StatusSeeOther)
	}
}

func (api *API) revokeAPIKeyInTenant(w http.ResponseWriter, r *http.Request) bool {
	key, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusNotFound, "API key not found")
		return false
	}
	user := auth.GetUserFromContext(r.Context())
	err = api.db.RevokeAPIKey(r.Context(), key.String(), user.TenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "API key not found")
		return false
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to revoke API key")
		return false
	}
	return true
}
