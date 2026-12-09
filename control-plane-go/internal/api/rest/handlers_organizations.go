package rest

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
)

func (api *API) listOrganizations(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	orgs, err := api.visibleOrganizations(r.Context(), user)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to list organizations")
		return
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{"data": orgs})
}

func (api *API) visibleOrganizations(ctx context.Context, user *database.User) ([]*database.Organization, error) {
	if user.Role == auth.RoleAdmin {
		return api.db.ListOrganizations(ctx, user.TenantID)
	}
	userOrgs, err := api.db.GetUserOrganizations(ctx, user.TenantID, user.ID)
	if err != nil {
		return nil, err
	}
	var orgs []*database.Organization
	for _, membership := range userOrgs {
		if membership.Status != "active" {
			continue
		}
		org, err := api.db.GetOrganizationByID(ctx, membership.OrganizationID)
		if err == nil && org.TenantID == user.TenantID && org.Status == "active" {
			orgs = append(orgs, org)
		}
	}
	return orgs, nil
}

func (api *API) createOrganization(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	// Auto-generate slug if not provided
	if req.Slug == "" {
		req.Slug = slugify(req.Name)
	}

	org := &database.Organization{
		TenantID:    user.TenantID,
		Name:        req.Name,
		Slug:        req.Slug,
		Description: &req.Description,
		Status:      "active",
	}

	if err := api.db.CreateOrganization(r.Context(), org); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{"data": org})
}

func (api *API) getOrganization(w http.ResponseWriter, r *http.Request) {
	org := api.readOrganization(w, r, chi.URLParam(r, "id"))
	if org == nil {
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"data": org})
}

func (api *API) getOrganizationAgents(w http.ResponseWriter, r *http.Request) {
	org := api.readOrganization(w, r, chi.URLParam(r, "id"))
	if org == nil {
		return
	}

	// Get agents for this organization
	agents, err := api.db.ListAgentsByOrganization(r.Context(), org.TenantID, org.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"data": agents})
}

// Helper function to create URL-safe slugs
func slugify(s string) string {
	// Simple slugify - convert to lowercase and replace spaces with dashes
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "-")
	// Remove non-alphanumeric characters except dashes
	reg := regexp.MustCompile("[^a-z0-9-]+")
	return reg.ReplaceAllString(s, "")
}
