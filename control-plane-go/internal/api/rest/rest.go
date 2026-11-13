package rest

import (
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
)

type API struct {
	db          *database.Database
	authService *auth.AuthService
	startTime   time.Time

	// Reverse proxies
	grafanaProxy    *httputil.ReverseProxy
	jaegerProxy     *httputil.ReverseProxy
	prometheusProxy *httputil.ReverseProxy
	portainerProxy  *httputil.ReverseProxy
}

func NewAPI(db *database.Database) *API {
	api := &API{
		db:          db,
		authService: auth.NewAuthService(db),
		startTime:   time.Now(),
	}

	// Setup reverse proxies
	grafanaURL, _ := url.Parse("http://grafana:3000")
	api.grafanaProxy = httputil.NewSingleHostReverseProxy(grafanaURL)

	jaegerURL, _ := url.Parse("http://jaeger:16686")
	api.jaegerProxy = httputil.NewSingleHostReverseProxy(jaegerURL)

	prometheusURL, _ := url.Parse("http://prometheus:9090")
	api.prometheusProxy = httputil.NewSingleHostReverseProxy(prometheusURL)

	portainerURL, _ := url.Parse("http://portainer:9000")
	api.portainerProxy = httputil.NewSingleHostReverseProxy(portainerURL)

	return api
}

func (api *API) RegisterRoutes(r chi.Router) {
	// Serve static files (public)
	fileServer := http.FileServer(http.Dir("static"))
	r.Handle("/static/*", http.StripPrefix("/static/", fileServer))
	
	// Public routes
	r.Get("/health", api.healthCheck)
	r.Get("/login", api.loginPage)
	r.Post("/login", api.handleLogin)
	r.Get("/logout", api.handleLogout)

	// Protected Web UI routes (require authentication)
	r.Group(func(r chi.Router) {
		r.Use(api.authService.AuthMiddleware)

		r.Get("/", api.webDashboard)
		r.Get("/agents", api.webAgents)
		r.Get("/agents/{id}", api.webAgentDetail)
		r.Get("/metrics", api.webMetrics)
		r.Get("/metrics/{id}", api.webAgentMetrics)
		
		// New unified Settings page
		r.Get("/settings", api.handleSettingsPage)
		
		// Settings sub-routes with RBAC
		r.Get("/settings/users", api.handleSettingsUsersPage)
		
		// Settings sub-routes
		r.Post("/settings/profile", api.handleProfile)
		r.Post("/settings/password", api.handleChangePassword)
		r.Post("/settings/logout-all", api.handleLogoutAll)
		
		// Settings - Organizations (admin only)
		r.Post("/settings/organizations/create", api.handleCreateOrganization)
		r.Post("/settings/organizations/update", api.handleUpdateOrganization)
		r.Post("/settings/organizations/{id}/delete", api.handleDeleteOrganization)
		
		// Settings - API Keys (admin only)
		r.Post("/settings/api-keys/create", api.handleCreateAPIKey)
		r.Post("/settings/api-keys/{id}/revoke", api.handleRevokeAPIKey)
		
		// Settings - Users (admin only)
		r.Post("/settings/users/create", api.handleCreateUser)
		r.Post("/settings/users/update", api.handleUpdateUser)
		r.Post("/settings/users/{id}/delete", api.handleDeleteUser)
		
		// Settings - Sessions
		r.Post("/settings/sessions/{id}/revoke", api.handleRevokeSession)
		
		// API endpoints for user-organization management (admin only)
		r.Get("/api/users/{id}/organizations", api.handleGetUserOrganizations)
		r.Post("/api/users/{id}/organizations", api.handleAddUserToOrganization)
		r.Put("/api/users/{id}/organizations/{orgId}", api.handleUpdateUserOrganizationRole)
		r.Delete("/api/users/{id}/organizations/{orgId}", api.handleRemoveUserFromOrganization)
		
		// Legacy redirects (for backwards compatibility)
		r.Get("/profile", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/settings#profile", http.StatusMovedPermanently)
		})
		r.Get("/organizations", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/settings#organizations", http.StatusMovedPermanently)
		})
		r.Get("/api-keys", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/settings#apikeys", http.StatusMovedPermanently)
		})

		// Reverse proxy routes (authenticated)
		r.HandleFunc("/grafana/*", api.proxyToGrafana)
		r.HandleFunc("/jaeger/*", api.proxyToJaeger)
		r.HandleFunc("/prometheus/*", api.proxyToPrometheus)
		r.HandleFunc("/portainer/*", api.proxyToPortainer)
	})

	// API v1
	r.Route("/api/v1", func(r chi.Router) {
		// Auth endpoint (public)
		r.Post("/auth/login", api.login)
		
		// Agent endpoints (protected with API key authentication)
		r.Group(func(r chi.Router) {
			r.Use(api.authService.AgentAuthMiddleware)
			
			r.Get("/agents/{id}/commands/pending", api.getPendingCommands)
			r.Post("/agents/{id}/services/sync", api.syncAgentServices)
			r.Post("/commands/{commandId}/result", api.updateCommandResult)
		})

		// Protected API routes (web user authentication)
		r.Group(func(r chi.Router) {
			r.Use(api.authService.AuthMiddleware)

			// Organizations (accessible to all authenticated users, filtered by role in handler)
			r.Get("/organizations", api.listOrganizations)
			
			// Organization management (admin only)
			r.With(api.authService.RequireRole(auth.RoleAdmin)).Group(func(r chi.Router) {
				r.Post("/organizations", api.createOrganization)
				r.Get("/organizations/{id}", api.getOrganization)
				r.Get("/organizations/{id}/agents", api.getOrganizationAgents)
			})

			// Agents (all authenticated users can view)
			r.Get("/agents", api.listAgents)
			r.Get("/agents/{id}", api.getAgent)
			r.Get("/agents/{id}/activity", api.getAgentActivity)

			// Users (all authenticated users can view)
			r.Get("/users", api.listUsers)
			r.Get("/users/{id}", api.getUser)

			// Agent management (admin/operator)
			r.With(api.authService.RequireWrite).Group(func(r chi.Router) {
				r.Post("/agents/{id}/execute", api.executeCommand)
				r.Post("/agents/{id}/approve", api.approveAgent)
			})

			// Agent deletion (admin only)
			r.With(api.authService.RequireAdmin).Delete("/agents/{id}", api.deleteAgent)

			// Commands (admin/operator can view)
			r.Get("/commands/{commandId}", api.getCommand)

			// Services (all can view, admin/operator can control)
			r.Get("/agents/{id}/services", api.getAgentServices)
			r.With(api.authService.RequireWrite).Group(func(r chi.Router) {
				r.Post("/services/{id}/{action}", api.controlService)
			})
			
			// Activity Logs (all authenticated)
			r.Get("/agents/{id}/activity", api.getAgentActivityLogs)

			// Stats (all authenticated)
			r.Get("/stats", api.getStats)
			r.Get("/metrics", api.getMetrics)
			
			// API Key Management (admin only)
			r.With(api.authService.RequireAdmin).Group(func(r chi.Router) {
				r.Get("/api-keys", api.listAPIKeys)
				r.Post("/api-keys", api.createAPIKey)
				r.Delete("/api-keys/{id}", api.revokeAPIKey)
			})
		})
	})
}

// Proxy handlers
func (api *API) proxyToGrafana(w http.ResponseWriter, r *http.Request) {
	r.URL.Path = r.URL.Path[8:] // Remove /grafana prefix
	api.grafanaProxy.ServeHTTP(w, r)
}

func (api *API) proxyToJaeger(w http.ResponseWriter, r *http.Request) {
	r.URL.Path = r.URL.Path[7:] // Remove /jaeger prefix
	api.jaegerProxy.ServeHTTP(w, r)
}

func (api *API) proxyToPrometheus(w http.ResponseWriter, r *http.Request) {
	r.URL.Path = r.URL.Path[11:] // Remove /prometheus prefix
	api.prometheusProxy.ServeHTTP(w, r)
}

func (api *API) proxyToPortainer(w http.ResponseWriter, r *http.Request) {
	r.URL.Path = r.URL.Path[10:] // Remove /portainer prefix
	api.portainerProxy.ServeHTTP(w, r)
}

func (api *API) getMetrics(w http.ResponseWriter, r *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	metrics := map[string]interface{}{
		"system": map[string]interface{}{
			"uptime_seconds": time.Since(api.startTime).Seconds(),
			"goroutines":     runtime.NumGoroutine(),
			"memory": map[string]interface{}{
				"alloc_mb":       m.Alloc / 1024 / 1024,
				"total_alloc_mb": m.TotalAlloc / 1024 / 1024,
				"sys_mb":         m.Sys / 1024 / 1024,
				"heap_alloc_mb":  m.HeapAlloc / 1024 / 1024,
				"heap_sys_mb":    m.HeapSys / 1024 / 1024,
			},
			"gc": map[string]interface{}{
				"num_gc":   m.NumGC,
				"pause_ns": m.PauseNs[(m.NumGC+255)%256],
			},
		},
		"process": map[string]interface{}{
			"pid":        os.Getpid(),
			"go_version": runtime.Version(),
			"num_cpu":    runtime.NumCPU(),
		},
		"timestamp": time.Now().Format(time.RFC3339),
	}

	respondJSON(w, http.StatusOK, metrics)
}

func (api *API) indexPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	html := `<!DOCTYPE html>
<html>
<head>
    <title>AI-DevOps Control Plane</title>
    <style>
        body { font-family: Arial; margin: 50px; background: #f5f5f5; }
        .container { max-width: 800px; margin: 0 auto; background: white; padding: 30px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; }
        .status { color: green; font-weight: bold; }
        .links { margin-top: 20px; }
        .links a { display: block; margin: 10px 0; color: #007bff; text-decoration: none; }
        .links a:hover { text-decoration: underline; }
    </style>
</head>
<body>
    <div class="container">
        <h1>🚀 AI-DevOps Control Plane (Go)</h1>
        <p class="status">✅ Status: Running</p>
        <div class="links">
            <h3>Available Endpoints:</h3>
            <a href="/health">Health Check</a>
            <a href="/api/v1/agents">API: List Agents</a>
            <a href="/api/v1/stats">API: Statistics</a>
        </div>
        <div style="margin-top: 30px; padding: 20px; background: #f8f9fa; border-radius: 4px;">
            <h3>gRPC Endpoint:</h3>
            <p><code>localhost:9444</code></p>
            <p>Methods: Register, Heartbeat, ReportInventory</p>
        </div>
    </div>
</body>
</html>`
	w.Write([]byte(html))
}

// Delete agent
func (api *API) deleteAgent(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")

	query := `DELETE FROM agents WHERE id = $1`
	result, err := api.db.Pool.Exec(r.Context(), query, agentID)
	if err != nil {
		respondJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "Failed to delete agent",
		})
		return
	}

	if result.RowsAffected() == 0 {
		respondJSON(w, http.StatusNotFound, map[string]interface{}{
			"error": "Agent not found",
		})
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Agent deleted successfully",
	})
}

func (api *API) getAgentActivity(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	
	// Get limit from query param (default 50)
	limit := 50
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}
	
	activities, err := api.db.GetAgentActivityLog(r.Context(), agentID, limit)
	if err != nil {
		respondJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "Failed to get activity log",
		})
		return
	}
	
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"data": activities,
	})
}

func (api *API) healthCheck(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().Format(time.RFC3339),
	})
}

func (api *API) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// TODO: Implement authentication
	respondJSON(w, http.StatusOK, map[string]string{
		"access_token": "todo-implement-jwt",
		"token_type":   "Bearer",
	})
}

func (api *API) listAgents(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var agents []database.Agent
	var err error

	// IMPORTANT: Always filter by tenant_id for multi-tenancy isolation
	// Admin sees all agents in their tenant, non-admin sees only their organization's agents
	if user.Role == "admin" {
		// Admin sees all agents in their tenant
		agents, err = api.db.ListAgentsByTenant(r.Context(), user.TenantID)
	} else {
		// Get user's organization IDs
		orgIDs, err := api.db.GetUserOrganizationIDs(r.Context(), user.ID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to get user organizations")
			return
		}

		// Filter agents by user's organizations
		agents, err = api.db.ListAgentsByOrganizations(r.Context(), orgIDs)
	}

	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch agents")
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"data":  agents,
		"total": len(agents),
	})
}

func (api *API) getAgent(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")

	agent, err := api.db.GetAgent(r.Context(), agentID)
	if err != nil {
		respondError(w, http.StatusNotFound, "Agent not found")
		return
	}

	respondJSON(w, http.StatusOK, agent)
}

func (api *API) approveAgent(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")

	err := api.db.ApproveAgent(r.Context(), agentID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to approve agent")
		return
	}

	// Log audit event
	auditLog := &database.AuditLog{
		EventType:    "agent_approve",
		Actor:        "web-ui", // TODO: use actual username from session
		AgentID:      &agentID,
		ResourceType: strPtr("agent"),
		ResourceID:   &agentID,
		Action:       "approve",
		Status:       "success",
		Message:      "Agent approved by administrator",
	}
	if err := api.db.CreateActivityLog(r.Context(), auditLog); err != nil {
		log.Printf("Warning: failed to log audit event: %v", err)
	}

	respondJSON(w, http.StatusOK, map[string]string{
		"id":     agentID,
		"status": "approved",
	})
}

func (api *API) getStats(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	orgID := r.URL.Query().Get("organization_id")
	
	var stats *database.Stats
	var err error
	
	// Admin sees all stats, regular users see only their organizations' stats
	if user.Role == "admin" {
		if orgID != "" {
			stats, err = api.db.GetStatsByOrganization(r.Context(), orgID)
		} else {
			stats, err = api.db.GetStats(r.Context())
		}
	} else {
		// Get user's organization IDs
		userOrgIDs, err := api.db.GetUserOrganizationIDs(r.Context(), user.ID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to get user organizations")
			return
		}

		if orgID != "" {
			// Check if user has access to this organization
			hasAccess := false
			for _, id := range userOrgIDs {
				if id == orgID {
					hasAccess = true
					break
				}
			}
			if !hasAccess {
				respondError(w, http.StatusForbidden, "Access denied")
				return
			}
			stats, err = api.db.GetStatsByOrganization(r.Context(), orgID)
		} else {
			// Get combined stats for all user's organizations
			stats, err = api.db.GetStatsByOrganizations(r.Context(), userOrgIDs)
		}
	}
	
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch stats")
		return
	}

	respondJSON(w, http.StatusOK, stats)
}

// Users handlers
func (api *API) listUsers(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// RBAC: Admin sees all users in their tenant, non-admin sees only their organization's users
	if user.Role == "admin" {
		// Global Admin sees all users in their tenant
		users, err := api.db.ListUsersByTenant(r.Context(), user.TenantID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to fetch users")
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"data":  users,
			"total": len(users),
		})
	} else {
		// Org Admin/User sees only users from their organizations
		orgIDs, err := api.db.GetUserOrganizationIDs(r.Context(), user.ID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to get user organizations")
			return
		}

		// Filter users by user's organizations
		users, err := api.db.ListUsersByOrganizations(r.Context(), orgIDs)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to fetch users")
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"data":  users,
			"total": len(users),
		})
	}
}

func (api *API) getUser(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	userID := chi.URLParam(r, "id")

	// Validate that the user belongs to the current tenant context before fetching
	fetchedUser, err := api.db.GetUserByIDByTenant(r.Context(), userID, user.TenantID)
	if err != nil {
		if err.Error() == "user not found or tenant mismatch" {
			respondError(w, http.StatusForbidden, "User does not belong to your tenant")
			return
		}
		respondError(w, http.StatusNotFound, "User not found")
		return
	}

	respondJSON(w, http.StatusOK, fetchedUser)
}

// Helper functions
func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, map[string]interface{}{
		"error": map[string]string{
			"message": message,
		},
	})
}
