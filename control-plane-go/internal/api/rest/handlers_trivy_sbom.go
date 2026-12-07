package rest

import (
	"errors"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/security"
	"github.com/jackc/pgx/v5"
)

func (api *API) importTrivySBOM(w http.ResponseWriter, r *http.Request) {
	agentID, assetID, ok := agentAssetIDs(r)
	if !ok {
		respondError(w, http.StatusNotFound, "Image asset not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, security.MaxTrivySBOMBytes)
	sbom, err := security.ReadTrivyImageSBOM(r.Body)
	if err != nil {
		var limitError *http.MaxBytesError
		if errors.As(err, &limitError) {
			respondError(w, http.StatusRequestEntityTooLarge, "CycloneDX SBOM exceeds the import limit")
			return
		}
		respondError(w, http.StatusBadRequest, "Expected a CycloneDX container image SBOM with an immutable digest")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	record, err := api.db.SaveTrivySBOM(r.Context(), agentID, assetID, user, readViewerID(user), sbom)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondError(w, http.StatusNotFound, "Image asset not found")
	case errors.Is(err, database.ErrTrivyImageMismatch):
		respondError(w, http.StatusUnprocessableEntity, "SBOM digest does not match the image asset")
	case err != nil:
		respondError(w, http.StatusInternalServerError, "Failed to import Trivy SBOM")
	default:
		respondJSON(w, http.StatusOK, record)
	}
}

func (api *API) getTrivySBOM(w http.ResponseWriter, r *http.Request) {
	agentID, assetID, ok := agentAssetIDs(r)
	if !ok {
		respondError(w, http.StatusNotFound, "Image SBOM not found")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	record, err := api.db.GetTrivySBOM(r.Context(), agentID, user.TenantID, assetID, readViewerID(user))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Image SBOM not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to read Trivy SBOM")
		return
	}
	respondJSON(w, http.StatusOK, record)
}
