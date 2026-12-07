package rest

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (api *API) importTrivyHostScan(w http.ResponseWriter, r *http.Request) {
	agentID, assetID, ok := agentAssetIDs(r)
	if !ok {
		respondError(w, http.StatusNotFound, "Host asset not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, security.MaxTrivyHostReportBytes)
	report, err := security.ReadTrivyHostScan(r.Body)
	if err != nil {
		var limitError *http.MaxBytesError
		if errors.As(err, &limitError) {
			respondError(w, http.StatusRequestEntityTooLarge, "Trivy host report exceeds the import limit")
			return
		}
		respondError(w, http.StatusBadRequest, "Expected a Trivy v2 filesystem report with a complete operating system package list")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	saved, err := api.db.SaveTrivyHostScan(r.Context(), agentID, assetID, user, readViewerID(user), report)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondError(w, http.StatusNotFound, "Host asset not found")
	case errors.Is(err, database.ErrTrivyHostPackageMismatch):
		respondError(w, http.StatusUnprocessableEntity, "The package list does not match the host's current inventory")
	case err != nil:
		log.Printf("import Trivy host report for %s: %v", assetID, err)
		respondError(w, http.StatusInternalServerError, "Failed to import Trivy host report")
	default:
		respondJSON(w, http.StatusOK, saved)
	}
}

func (api *API) getTrivyHostScan(w http.ResponseWriter, r *http.Request) {
	agentID, _, ok := agentAssetIDs(r)
	if !ok {
		respondError(w, http.StatusNotFound, "Host report not found")
		return
	}
	_, page, ok := api.readTrivyHostFindings(w, r, &agentID)
	if ok {
		respondJSON(w, http.StatusOK, page)
	}
}

func (api *API) webTrivyHostFindings(w http.ResponseWriter, r *http.Request) {
	search, page, ok := api.readTrivyHostFindings(w, r, nil)
	if !ok {
		return
	}
	path := "/assets/" + page.AssetID + "/host-findings"
	filters := url.Values{}
	if search != "" {
		filters.Set("q", search)
	}
	previous, next := pagedTrivyLinks(path, filters, page.Page, page.PageSize, len(page.Findings), page.Filtered)
	api.renderTemplate(w, "trivy-host-findings", map[string]any{
		"Title": "Host Findings", "PageTitle": "Host Findings", "Active": "assets",
		"User": auth.GetUserFromContext(r.Context()), "Page": page, "Query": search, "PreviousURL": previous, "NextURL": next,
	})
}

func (api *API) readTrivyHostFindings(w http.ResponseWriter, r *http.Request, agentID *string) (string, database.TrivyHostFindingsPage, bool) {
	assetID, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Host report not found")
		return "", database.TrivyHostFindingsPage{}, false
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid finding filters")
		return "", database.TrivyHostFindingsPage{}, false
	}
	search := strings.TrimSpace(values.Get("q"))
	page, err := parseInventoryPage(values.Get("page"), database.TrivyHostPageSize)
	if err != nil || !validInventorySearch(search) {
		respondError(w, http.StatusBadRequest, "Invalid finding filters")
		return "", database.TrivyHostFindingsPage{}, false
	}
	user := auth.GetUserFromContext(r.Context())
	result, err := api.db.GetTrivyHostScan(r.Context(), assetID.String(), user.TenantID, readViewerID(user), agentID, search, page)
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Host report not found")
		return search, result, false
	}
	if err != nil {
		log.Printf("read Trivy host report for %s: %v", assetID, err)
		respondError(w, http.StatusInternalServerError, "Failed to read Trivy host report")
		return search, result, false
	}
	return search, result, true
}
