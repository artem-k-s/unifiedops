package rest

import (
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

	var orgs []*database.Organization
	var err error

	// Admin sees all organizations
	if user.Role == "admin" {
		orgs, err = api.db.ListOrganizations(r.Context(), user.TenantID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		// Regular users see only their organizations
		userOrgs, errUser := api.db.GetUserOrganizations(r.Context(), user.ID)
		if errUser != nil {
			http.Error(w, errUser.Error(), http.StatusInternalServerError)
			return
		}

		// Convert to Organization objects
		for _, uo := range userOrgs {
			org, errOrg := api.db.GetOrganizationByID(r.Context(), uo.OrganizationID)
			if errOrg == nil {
				orgs = append(orgs, org)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"data": orgs})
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
	id := chi.URLParam(r, "id")

	org, err := api.db.GetOrganizationByID(r.Context(), id)
	if err != nil {
		http.Error(w, "organization not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"data": org})
}

func (api *API) getOrganizationAgents(w http.ResponseWriter, r *http.Request) {
	orgID := chi.URLParam(r, "id")

	// Verify organization exists
	_, err := api.db.GetOrganizationByID(r.Context(), orgID)
	if err != nil {
		http.Error(w, "organization not found", http.StatusNotFound)
		return
	}

	// Get agents for this organization
	agents, err := api.db.ListAgentsByOrganization(r.Context(), orgID)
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
