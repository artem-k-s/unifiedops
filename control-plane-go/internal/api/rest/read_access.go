package rest

import (
	"errors"
	"net/http"
	"slices"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func readViewerID(user *database.User) *string {
	if user.Role == auth.RoleAdmin {
		return nil
	}
	return &user.ID
}

func (api *API) requireAgentRead(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agentID := chi.URLParam(r, "id")
		if _, err := uuid.Parse(agentID); err != nil {
			respondError(w, http.StatusNotFound, "Agent not found")
			return
		}
		user := auth.GetUserFromContext(r.Context())
		visible, err := api.db.AgentVisible(r.Context(), agentID, user.TenantID, readViewerID(user))
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to check agent access")
			return
		}
		if !visible {
			respondError(w, http.StatusNotFound, "Agent not found")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (api *API) readOrganization(w http.ResponseWriter, r *http.Request, id string) *database.Organization {
	if _, err := uuid.Parse(id); err != nil {
		respondError(w, http.StatusNotFound, "Organization not found")
		return nil
	}
	org, err := api.db.GetOrganizationByID(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Organization not found")
		return nil
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to read organization")
		return nil
	}

	user := auth.GetUserFromContext(r.Context())
	if org.TenantID != user.TenantID {
		respondError(w, http.StatusNotFound, "Organization not found")
		return nil
	}
	if user.Role != auth.RoleAdmin {
		orgIDs, err := api.db.GetUserOrganizationIDs(r.Context(), user.ID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to check organization access")
			return nil
		}
		if !slices.Contains(orgIDs, org.ID) {
			respondError(w, http.StatusNotFound, "Organization not found")
			return nil
		}
	}
	return org
}
