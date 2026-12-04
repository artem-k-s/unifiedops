package rest

import (
	"log"
	"net/http"
	"strconv"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/go-chi/chi/v5"
)

// getAgentActivityLogs returns activity logs for a specific agent
func (api *API) getAgentActivityLogs(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	user := auth.GetUserFromContext(r.Context())

	// Get limit from query parameter (default 100, max 500)
	limitStr := r.URL.Query().Get("limit")
	limit := 100
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 500 {
			limit = l
		}
	}

	logs, err := api.db.GetActivityLogsByAgent(r.Context(), agentID, user.TenantID, readViewerID(user), limit)
	if err != nil {
		log.Printf("Could not read agent activity: %v", err)
		respondError(w, http.StatusInternalServerError, "Failed to read agent activity")
		return
	}

	respondJSON(w, http.StatusOK, logs)
}
