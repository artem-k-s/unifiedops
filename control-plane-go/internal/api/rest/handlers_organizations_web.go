package rest

import (
	"log"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
)

func (api *API) handleOrganizations(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil || user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	orgs, err := api.db.ListOrganizations(r.Context(), user.TenantID)
	if err != nil {
		log.Printf("Error listing organizations: %v", err)
		http.Error(w, "Failed to list organizations", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"PageTitle":     "Organizations",
		"Active":        "organizations",
		"User":          user,
		"Organizations": orgs,
	}

	api.renderTemplate(w, "organizations", data)
}

func (api *API) handleCreateOrganization(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil || user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/organizations?error=invalid_form", http.StatusSeeOther)
		return
	}

	name := r.FormValue("name")
	slug := r.FormValue("slug")
	description := r.FormValue("description")

	if name == "" || slug == "" {
		http.Redirect(w, r, "/organizations?error=missing_fields", http.StatusSeeOther)
		return
	}

	org := &database.Organization{
		TenantID:    user.TenantID,
		Name:        name,
		Slug:        slug,
		Description: &description,
		Status:      "active",
	}

	if err := api.db.CreateOrganization(r.Context(), org); err != nil {
		log.Printf("Error creating organization: %v", err)
		http.Redirect(w, r, "/organizations?error=create_failed", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/organizations?success=created", http.StatusSeeOther)
}

func (api *API) handleUpdateOrganization(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil || user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/organizations?error=invalid_form", http.StatusSeeOther)
		return
	}

	id := r.FormValue("id")
	name := r.FormValue("name")
	slug := r.FormValue("slug")
	description := r.FormValue("description")

	if id == "" || name == "" || slug == "" {
		http.Redirect(w, r, "/organizations?error=missing_fields", http.StatusSeeOther)
		return
	}

	org := &database.Organization{
		ID:          id,
		TenantID:    user.TenantID,
		Name:        name,
		Slug:        slug,
		Description: &description,
		Status:      "active",
	}

	if err := api.db.UpdateOrganization(r.Context(), org); err != nil {
		log.Printf("Error updating organization: %v", err)
		http.Redirect(w, r, "/organizations?error=update_failed", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/organizations?success=updated", http.StatusSeeOther)
}

func (api *API) handleDeleteOrganization(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil || user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	orgID := chi.URLParam(r, "id")
	if orgID == "" {
		http.Redirect(w, r, "/organizations?error=missing_id", http.StatusSeeOther)
		return
	}

	if err := api.db.DeleteOrganization(r.Context(), user.TenantID, orgID); err != nil {
		log.Printf("Error deleting organization: %v", err)
		http.Redirect(w, r, "/organizations?error=delete_failed", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/organizations?success=deleted", http.StatusSeeOther)
}
