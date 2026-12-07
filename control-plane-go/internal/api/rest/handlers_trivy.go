package rest

import (
	"errors"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func agentAssetIDs(r *http.Request) (agent, asset string, ok bool) {
	agentID, agentErr := uuid.Parse(chi.URLParam(r, "id"))
	assetID, assetErr := uuid.Parse(chi.URLParam(r, "assetId"))
	if agentErr != nil || assetErr != nil {
		return "", "", false
	}
	return agentID.String(), assetID.String(), true
}

func (api *API) importTrivyScan(w http.ResponseWriter, r *http.Request) {
	agentID, assetID, ok := agentAssetIDs(r)
	if !ok {
		respondError(w, http.StatusNotFound, "Image asset not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, security.MaxTrivyReportBytes)
	scan, err := security.ReadTrivyImageScan(r.Body)
	if err != nil {
		var limitError *http.MaxBytesError
		if errors.As(err, &limitError) {
			respondError(w, http.StatusRequestEntityTooLarge, "Trivy report exceeds the import limit")
			return
		}
		respondError(w, http.StatusBadRequest, "Expected a Trivy v2 image vulnerability report with an immutable digest")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	record, err := api.db.SaveTrivyScan(r.Context(), agentID, assetID, user, readViewerID(user), scan)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondError(w, http.StatusNotFound, "Image asset not found")
	case errors.Is(err, database.ErrTrivyImageMismatch):
		respondError(w, http.StatusUnprocessableEntity, "Report digest does not match the image asset")
	case err != nil:
		respondError(w, http.StatusInternalServerError, "Failed to import Trivy report")
	default:
		respondJSON(w, http.StatusOK, record)
	}
}

func (api *API) getTrivyScan(w http.ResponseWriter, r *http.Request) {
	agentID, assetID, ok := agentAssetIDs(r)
	if !ok {
		respondError(w, http.StatusNotFound, "Image scan not found")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	record, err := api.db.GetTrivyScan(r.Context(), agentID, user.TenantID, assetID, readViewerID(user))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Image scan not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to read Trivy report")
		return
	}
	respondJSON(w, http.StatusOK, record)
}

func (api *API) getTrivySummary(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	var orgID *string
	if id := r.URL.Query().Get("organization_id"); id != "" {
		org := api.readOrganization(w, r, id)
		if org == nil {
			return
		}
		orgID = &org.ID
	}
	summary, err := api.db.GetTrivySummary(r.Context(), user.TenantID, orgID, readViewerID(user))
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to read Trivy summary")
		return
	}
	respondJSON(w, http.StatusOK, summary)
}

func (api *API) webImageSecurity(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	organizations, err := api.visibleOrganizations(r.Context(), user)
	if err != nil {
		http.Error(w, "Failed to load organizations", http.StatusInternalServerError)
		return
	}
	var organizationID *string
	selected := r.URL.Query().Get("organization_id")
	if selected != "" {
		for _, organization := range organizations {
			if organization.ID == selected {
				organizationID = &organization.ID
				break
			}
		}
		if organizationID == nil {
			http.NotFound(w, r)
			return
		}
	}
	summary, err := api.db.GetTrivySummary(r.Context(), user.TenantID, organizationID, readViewerID(user))
	if err != nil {
		http.Error(w, "Failed to load image security", http.StatusInternalServerError)
		return
	}
	api.renderTemplate(w, "image-security", map[string]any{
		"Title": "Image Security", "PageTitle": "Image Security", "Active": "image-security", "User": user,
		"Organizations": organizations, "SelectedOrganization": selected, "Summary": summary,
	})
}
