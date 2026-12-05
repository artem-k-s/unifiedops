package rest

import (
	"errors"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (api *API) getAgentAssets(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Asset graph not found")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	graph, err := api.db.GetAgentAssets(r.Context(), agentID.String(), user.TenantID, readViewerID(user))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Asset graph not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to read asset graph")
		return
	}
	respondJSON(w, http.StatusOK, graph)
}
