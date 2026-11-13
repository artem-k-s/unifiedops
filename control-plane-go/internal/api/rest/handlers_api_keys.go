package rest

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
)

// listAPIKeys returns all API keys (admin only)
func (api *API) listAPIKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := api.db.ListAPIKeys(r.Context())
	if err != nil {
		log.Printf("Error listing API keys: %v", err)
		http.Error(w, "Failed to list API keys", http.StatusInternalServerError)
		return
	}

	// Mask keys for security (show only first 8 chars)
	for _, key := range keys {
		if len(key.Key) > 8 {
			key.Key = key.Key[:8] + "..." + key.Key[len(key.Key)-4:]
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(keys)
}

// createAPIKey creates a new API key (admin only)
func (api *API) createAPIKey(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		http.Error(w, "Name is required", http.StatusBadRequest)
		return
	}

	// Generate secure random API key
	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		log.Printf("Error generating API key: %v", err)
		http.Error(w, "Failed to generate API key", http.StatusInternalServerError)
		return
	}
	apiKey := "ak_" + base64.URLEncoding.EncodeToString(keyBytes)

	newKey := &database.APIKey{
		TenantID:    user.TenantID,
		Key:         apiKey,
		Name:        req.Name,
		Description: req.Description,
		Status:      "active",
		CreatedBy:   user.ID,
	}

	if err := api.db.CreateAPIKey(r.Context(), newKey); err != nil {
		log.Printf("Error creating API key: %v", err)
		http.Error(w, "Failed to create API key", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(newKey)
}

// revokeAPIKey revokes an API key (admin only)
func (api *API) revokeAPIKey(w http.ResponseWriter, r *http.Request) {
	keyID := chi.URLParam(r, "id")
	if keyID == "" {
		http.Error(w, "Key ID is required", http.StatusBadRequest)
		return
	}

	if err := api.db.RevokeAPIKey(r.Context(), keyID); err != nil {
		log.Printf("Error revoking API key: %v", err)
		http.Error(w, "Failed to revoke API key", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}