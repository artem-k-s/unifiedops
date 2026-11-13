package rest

import (
	"encoding/json"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/go-chi/chi/v5"
)

// executeCommand creates a command for agent to execute
func (api *API) executeCommand(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	
	var req struct {
		Command        string `json:"command"`
		TimeoutSeconds int    `json:"timeout_seconds"`
	}
	
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	
	if req.Command == "" {
		http.Error(w, "command is required", http.StatusBadRequest)
		return
	}
	
	// Validate timeout
	if req.TimeoutSeconds == 0 {
		req.TimeoutSeconds = 30
	}
	if req.TimeoutSeconds > 300 {
		http.Error(w, "timeout cannot exceed 300 seconds", http.StatusBadRequest)
		return
	}
	
	// Verify agent exists and check access
	agent, err := api.db.GetAgent(r.Context(), agentID)
	if err != nil {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	
	// Check if user has access to this agent's organization
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	
	// Admin has access to all agents
	if user.Role != "admin" {
		// Get user's organizations
		userOrgIDs, err := api.db.GetUserOrganizationIDs(r.Context(), user.ID)
		if err != nil {
			http.Error(w, "failed to check permissions", http.StatusInternalServerError)
			return
		}
		
		// Check if user has access to agent's organization
		hasAccess := false
		for _, orgID := range userOrgIDs {
			if orgID == agent.OrganizationID {
				hasAccess = true
				break
			}
		}
		
		if !hasAccess {
			http.Error(w, "access denied: agent belongs to different organization", http.StatusForbidden)
			return
		}
		
		// Check organization role - only org_admin can execute commands
		userOrgs, err := api.db.GetUserOrganizations(r.Context(), user.ID)
		if err != nil {
			http.Error(w, "failed to check permissions", http.StatusInternalServerError)
			return
		}
		
		canExecute := false
		for _, uo := range userOrgs {
			if uo.OrganizationID == agent.OrganizationID && uo.Role == "org_admin" {
				canExecute = true
				break
			}
		}
		
		if !canExecute {
			http.Error(w, "permission denied: only organization admins can execute commands", http.StatusForbidden)
			return
		}
	}
	
	// Create command
	cmd, err := api.db.CreateCommand(r.Context(), agentID, req.Command, req.TimeoutSeconds, "web-ui")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	
	// Log activity
	_ = api.db.LogAgentActivity(r.Context(), agentID, "command_created", req.Command, nil)
	
	json.NewEncoder(w).Encode(map[string]interface{}{"data": cmd})
}

// getCommand returns command status and result
func (api *API) getCommand(w http.ResponseWriter, r *http.Request) {
	commandID := chi.URLParam(r, "commandId")
	
	cmd, err := api.db.GetCommand(r.Context(), commandID)
	if err != nil {
		http.Error(w, "command not found", http.StatusNotFound)
		return
	}
	
	json.NewEncoder(w).Encode(map[string]interface{}{"data": cmd})
}

// updateCommandResult handles result submission from agent
func (api *API) updateCommandResult(w http.ResponseWriter, r *http.Request) {
	commandID := chi.URLParam(r, "commandId")
	
	var req struct {
		ExitCode int    `json:"exit_code"`
		Stdout   string `json:"stdout"`
		Stderr   string `json:"stderr"`
		Error    string `json:"error"`
	}
	
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	
	err := api.db.UpdateCommandResult(r.Context(), commandID, req.ExitCode, req.Stdout, req.Stderr, req.Error)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// getPendingCommands returns pending commands for agent (called by agent)
func (api *API) getPendingCommands(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	
	commands, err := api.db.GetPendingCommands(r.Context(), agentID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	
	json.NewEncoder(w).Encode(map[string]interface{}{"data": commands})
}