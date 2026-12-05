package rest

import (
	"errors"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func legacyAgentOperationGone(w http.ResponseWriter, _ *http.Request) {
	respondError(w, http.StatusGone, "This legacy agent operation has been retired")
}

func (api *API) getCommand(w http.ResponseWriter, r *http.Request) {
	commandID, err := uuid.Parse(chi.URLParam(r, "commandId"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Command not found")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	command, err := api.db.GetCommand(r.Context(), commandID.String(), user.TenantID, readViewerID(user))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Command not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to read command history")
		return
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{"data": command})
}
