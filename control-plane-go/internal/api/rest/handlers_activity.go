package rest

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

// getAgentActivityLogs returns activity logs for a specific agent
func (api *API) getAgentActivityLogs(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	
	// Get limit from query parameter (default 100, max 500)
	limitStr := r.URL.Query().Get("limit")
	limit := 100
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 500 {
			limit = l
		}
	}
	
	logs, err := api.db.GetActivityLogsByAgent(r.Context(), agentID, limit)
	if err != nil {
		respondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	
	respondJSON(w, http.StatusOK, logs)
}