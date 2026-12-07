package rest

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (api *API) getTrivyImageFindings(w http.ResponseWriter, r *http.Request) {
	_, _, findings, ok := api.readTrivyImageFindings(w, r)
	if ok {
		respondJSON(w, http.StatusOK, findings)
	}
}

func (api *API) readTrivyImageFindings(w http.ResponseWriter, r *http.Request) (string, string, database.TrivyImageFindingsPage, bool) {
	assetID, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Image findings not found")
		return "", "", database.TrivyImageFindingsPage{}, false
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid finding filters")
		return "", "", database.TrivyImageFindingsPage{}, false
	}
	search, state := strings.TrimSpace(values.Get("q")), values.Get("state")
	page, err := parseInventoryPage(values.Get("page"), database.TrivyFindingPageSize)
	if err != nil || !validInventorySearch(search) || (state != "" && state != "open" && state != "excepted") {
		respondError(w, http.StatusBadRequest, "Invalid finding filters")
		return "", "", database.TrivyImageFindingsPage{}, false
	}
	user := auth.GetUserFromContext(r.Context())
	result, err := api.db.GetTrivyImageFindings(r.Context(), assetID.String(), user.TenantID, readViewerID(user), search, state, page)
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Image findings not found")
		return search, state, result, false
	}
	if err != nil {
		log.Printf("read Trivy findings for image %s: %v", assetID, err)
		respondError(w, http.StatusInternalServerError, "Failed to read image findings")
		return search, state, result, false
	}
	return search, state, result, true
}
