package rest

import (
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
)

// webFleetReport renders the manager summary page. Data is loaded by the page
// from /api/v1/reports/fleet so the same numbers serve UI and API clients.
func (api *API) webFleetReport(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	api.renderTemplate(w, "fleet-report", map[string]interface{}{
		"Title":     "Fleet Report",
		"PageTitle": "Fleet Report",
		"Active":    "fleet-report",
		"User":      user,
	})
}

// getFleetReport returns the manager summary. Scope rules are identical to the
// other read endpoints: the tenant comes from the session, an organization
// parameter must pass readOrganization, and a non-admin is additionally limited
// to their active organizations inside SQL.
func (api *API) getFleetReport(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var orgFilter *string
	var orgName string
	if requested := r.URL.Query().Get("organization_id"); requested != "" {
		org := api.readOrganization(w, r, requested)
		if org == nil {
			return
		}
		orgFilter = &org.ID
		orgName = org.Name
	}
	report, err := api.db.GetFleetReport(r.Context(), user.TenantID, orgFilter, readViewerID(user))
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to build fleet report")
		return
	}
	report.Scope.OrganizationName = orgName
	respondJSON(w, http.StatusOK, report)
}
