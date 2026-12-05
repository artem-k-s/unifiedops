package rest

import (
	"errors"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (api *API) approveAgent(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Agent not found")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	err = api.db.ApproveAgent(r.Context(), agentID.String(), user, readViewerID(user))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Agent not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to approve agent")
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"id": agentID.String(), "status": "approved"})
}

func (api *API) deleteAgent(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Agent not found")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	err = api.db.DeleteAgent(r.Context(), agentID.String(), user, readViewerID(user))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Agent not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to delete agent")
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"message": "Agent deleted successfully"})
}
