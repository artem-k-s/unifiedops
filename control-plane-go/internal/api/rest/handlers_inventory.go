package rest

import (
	"errors"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (api *API) getAgentInventory(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Inventory not found")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	inventory, err := api.db.GetAgentInventory(r.Context(), agentID.String(), user.TenantID, readViewerID(user))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Inventory not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to read inventory")
		return
	}
	respondJSON(w, http.StatusOK, inventory)
}
