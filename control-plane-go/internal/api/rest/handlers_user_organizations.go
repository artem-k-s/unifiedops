package rest

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// handleGetUserOrganizations returns all organizations for a user with their roles
func (api *API) handleGetUserOrganizations(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUserFromContext(r.Context())
	if currentUser == nil || currentUser.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	userID := chi.URLParam(r, "id")
	if userID == "" {
		http.Error(w, "Missing user ID", http.StatusBadRequest)
		return
	}

	userOrgs, err := api.db.GetUserOrganizations(r.Context(), currentUser.TenantID, userID)
	if err != nil {
		log.Printf("Error getting user organizations: %v", err)
		http.Error(w, "Failed to get user organizations", http.StatusInternalServerError)
		return
	}

	// Ensure we return empty array instead of null
	if userOrgs == nil {
		userOrgs = []*database.UserOrganization{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(userOrgs)
}

// handleAddUserToOrganization adds a user to an organization with a role
func (api *API) handleAddUserToOrganization(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUserFromContext(r.Context())
	if currentUser == nil || currentUser.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	userID := chi.URLParam(r, "id")
	if userID == "" {
		http.Error(w, "Missing user ID", http.StatusBadRequest)
		return
	}

	var req struct {
		OrganizationID string `json:"organization_id"`
		Role           string `json:"role"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	if req.OrganizationID == "" || req.Role == "" {
		http.Error(w, "Missing organization_id or role", http.StatusBadRequest)
		return
	}

	userOrg := &database.UserOrganization{
		UserID:         userID,
		OrganizationID: req.OrganizationID,
		Role:           req.Role,
		Status:         "active",
	}

	if err := api.db.AddUserToOrganization(r.Context(), currentUser.TenantID, userOrg); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		log.Printf("Error adding user to organization: %v", err)
		http.Error(w, "Failed to add user to organization", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"status": "success"})
}

// handleUpdateUserOrganizationRole updates the role of a user in an organization
func (api *API) handleUpdateUserOrganizationRole(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUserFromContext(r.Context())
	if currentUser == nil || currentUser.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	userID := chi.URLParam(r, "id")
	orgID := chi.URLParam(r, "orgId")

	if userID == "" || orgID == "" {
		http.Error(w, "Missing user ID or organization ID", http.StatusBadRequest)
		return
	}

	var req struct {
		Role string `json:"role"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	if req.Role == "" {
		http.Error(w, "Missing role", http.StatusBadRequest)
		return
	}

	if err := api.db.UpdateUserOrganizationRole(r.Context(), currentUser.TenantID, userID, orgID, req.Role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		log.Printf("Error updating user organization role: %v", err)
		http.Error(w, "Failed to update role", http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"status": "success"})
}

// handleRemoveUserFromOrganization removes a user from an organization
func (api *API) handleRemoveUserFromOrganization(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUserFromContext(r.Context())
	if currentUser == nil || currentUser.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	userID := chi.URLParam(r, "id")
	orgID := chi.URLParam(r, "orgId")

	if userID == "" || orgID == "" {
		http.Error(w, "Missing user ID or organization ID", http.StatusBadRequest)
		return
	}

	if err := api.db.RemoveUserFromOrganization(r.Context(), currentUser.TenantID, userID, orgID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		log.Printf("Error removing user from organization: %v", err)
		http.Error(w, "Failed to remove user from organization", http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"status": "success"})
}
