package rest

import (
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
)

func (api *API) getTrivyFixes(w http.ResponseWriter, r *http.Request) {
	_, result, ok := api.readTrivyFixes(w, r)
	if ok {
		respondJSON(w, http.StatusOK, result)
	}
}

func (api *API) webTrivyFixes(w http.ResponseWriter, r *http.Request) {
	filters, result, ok := api.readTrivyFixes(w, r)
	if !ok {
		return
	}
	user := auth.GetUserFromContext(r.Context())
	organizations, err := api.visibleOrganizations(r.Context(), user)
	if err != nil {
		log.Printf("read organizations for Trivy fixes: %v", err)
		http.Error(w, "Failed to load organizations", http.StatusInternalServerError)
		return
	}
	previous, next := pagedTrivyLinks("/security/fixes", filters, result.Page, result.PageSize, len(result.Candidates), result.Total)
	api.renderTemplate(w, "trivy-fixes", map[string]any{
		"Title": "Reported Fixes", "PageTitle": "Reported Fixes", "Active": "", "User": user,
		"Organizations": organizations, "OrganizationID": filters.Get("organization_id"), "Query": filters.Get("q"),
		"Kind": filters.Get("kind"), "Page": result, "PreviousURL": previous, "NextURL": next,
	})
}

func (api *API) readTrivyFixes(w http.ResponseWriter, r *http.Request) (url.Values, database.TrivyFixPage, bool) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid fix filters")
		return nil, database.TrivyFixPage{}, false
	}
	search, kind := strings.TrimSpace(values.Get("q")), values.Get("kind")
	page, err := parseInventoryPage(values.Get("page"), database.TrivyFixPageSize)
	if err != nil || !validInventorySearch(search) || (kind != "" && kind != "host" && kind != "docker_image") {
		respondError(w, http.StatusBadRequest, "Invalid fix filters")
		return nil, database.TrivyFixPage{}, false
	}
	filters := url.Values{}
	if search != "" {
		filters.Set("q", search)
	}
	if kind != "" {
		filters.Set("kind", kind)
	}
	var organizationID *string
	if id := values.Get("organization_id"); id != "" {
		organization := api.readOrganization(w, r, id)
		if organization == nil {
			return nil, database.TrivyFixPage{}, false
		}
		organizationID = &organization.ID
		filters.Set("organization_id", organization.ID)
	}
	user := auth.GetUserFromContext(r.Context())
	result, err := api.db.ListTrivyFixCandidates(r.Context(), user.TenantID, readViewerID(user), organizationID, kind, search, page)
	if err != nil {
		log.Printf("read Trivy fixes: %v", err)
		respondError(w, http.StatusInternalServerError, "Failed to read reported fixes")
		return nil, result, false
	}
	return filters, result, true
}
