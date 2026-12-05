package rest

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
)

// getAgentServices returns all services for a specific agent
func (api *API) getAgentServices(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")

	user := auth.GetUserFromContext(r.Context())
	services, err := api.db.GetServicesByAgent(r.Context(), agentID, user.TenantID, readViewerID(user))
	if err != nil {
		log.Printf("Error fetching services for agent %s: %v", agentID, err)
		// Return empty array instead of error for better UX
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]database.Service{})
		return
	}

	// Always return valid array, never null
	if services == nil {
		services = []database.Service{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(services)
}
