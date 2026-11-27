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

	services, err := api.db.GetServicesByAgent(r.Context(), agentID)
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

// syncAgentServices receives service discovery data from agent
func (api *API) syncAgentServices(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")

	var services []database.Service
	if err := json.NewDecoder(r.Body).Decode(&services); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Upsert all services
	for _, service := range services {
		service.AgentID = agentID
		if err := api.db.UpsertService(r.Context(), &service); err != nil {
			log.Printf("Error upserting service %s for agent %s: %v", service.Name, agentID, err)
		}
	}

	log.Printf("✅ Synced %d services for agent %s", len(services), agentID)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "ok",
		"synced":   len(services),
		"agent_id": agentID,
	})
}

// controlService handles start/stop/restart commands for a service
func (api *API) controlService(w http.ResponseWriter, r *http.Request) {
	serviceID := chi.URLParam(r, "id")
	action := chi.URLParam(r, "action")

	// Validate action
	if action != "start" && action != "stop" && action != "restart" {
		http.Error(w, "Invalid action. Must be: start, stop, or restart", http.StatusBadRequest)
		return
	}

	// Get service to find agent_id
	service, err := api.db.GetService(r.Context(), serviceID)
	if err != nil {
		log.Printf("Error fetching service %s: %v", serviceID, err)
		http.Error(w, "Service not found", http.StatusNotFound)
		return
	}

	// Get agent to determine platform and check access
	agent, err := api.db.GetAgent(r.Context(), service.AgentID)
	if err != nil {
		log.Printf("Error fetching agent %s: %v", service.AgentID, err)
		http.Error(w, "Agent not found", http.StatusNotFound)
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
			http.Error(w, "access denied: service belongs to different organization", http.StatusForbidden)
			return
		}

		// Check organization role - only org_admin can control services
		userOrgs, err := api.db.GetUserOrganizations(r.Context(), user.ID)
		if err != nil {
			http.Error(w, "failed to check permissions", http.StatusInternalServerError)
			return
		}

		canControl := false
		for _, uo := range userOrgs {
			if uo.OrganizationID == agent.OrganizationID && uo.Role == "org_admin" {
				canControl = true
				break
			}
		}

		if !canControl {
			http.Error(w, "permission denied: only organization admins can control services", http.StatusForbidden)
			return
		}
	}

	// Build platform-specific command
	var command string
	if agent.Platform == "linux" {
		command = buildLinuxServiceCommand(service.Name, action)
	} else if agent.Platform == "windows" {
		command = buildWindowsServiceCommand(service.Name, action)
	} else {
		http.Error(w, "Unsupported platform", http.StatusBadRequest)
		return
	}

	// Create command via existing command execution API
	cmd, err := api.db.CreateCommand(r.Context(), service.AgentID, command, 30, "web-ui")
	if err != nil {
		log.Printf("Error creating service control command: %v", err)
		http.Error(w, "Failed to create command", http.StatusInternalServerError)
		return
	}

	log.Printf("🔧 Service control: %s %s on agent %s (command: %s)", action, service.Name, agent.Hostname, cmd.ID)
	
	// Log activity
	auditLog := &database.AuditLog{
		EventType:    "service_control",
		Actor:        "web-ui",
		AgentID:      &service.AgentID,
		ResourceType: strPtr("service"),
		ResourceID:   &serviceID,
		ResourceName: &service.Name,
		Action:       action,
		Status:       "pending",
		Message:      "Command sent to agent",
	}
	if err := api.db.CreateActivityLog(r.Context(), auditLog); err != nil {
		log.Printf("Warning: failed to log activity: %v", err)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":       "ok",
		"command_id":   cmd.ID,
		"service_id":   serviceID,
		"service_name": service.Name,
		"action":       action,
		"command":      command,
	})
}

// Helper function for string pointer
func strPtr(s string) *string {
	return &s
}

// buildLinuxServiceCommand creates systemctl command
func buildLinuxServiceCommand(serviceName, action string) string {
	return "sudo systemctl " + action + " " + serviceName
}

// buildWindowsServiceCommand creates Windows service command
func buildWindowsServiceCommand(serviceName, action string) string {
	switch action {
	case "start":
		return "Start-Service -Name '" + serviceName + "'"
	case "stop":
		return "Stop-Service -Name '" + serviceName + "'"
	case "restart":
		return "Restart-Service -Name '" + serviceName + "'"
	default:
		return ""
	}
}