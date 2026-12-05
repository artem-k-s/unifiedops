package rest

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"path/filepath"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
)

// Web handlers for HTML pages
func (api *API) webDashboard(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	api.renderTemplate(w, "dashboard", map[string]interface{}{
		"Title":     "Dashboard",
		"PageTitle": "Dashboard",
		"Active":    "dashboard",
		"User":      user,
	})
}

func (api *API) webAgents(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	api.renderTemplate(w, "agents", map[string]interface{}{
		"Title":     "Agents",
		"PageTitle": "Agent Management",
		"Active":    "agents",
		"User":      user,
	})
}

func (api *API) webAgentDetail(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	user := auth.GetUserFromContext(r.Context())

	api.renderTemplate(w, "agent-detail", map[string]interface{}{
		"Title":     "Agent Details",
		"PageTitle": "Agent Details",
		"Active":    "agents",
		"AgentID":   agentID,
		"User":      user,
	})
}

func (api *API) webMetrics(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	api.renderTemplate(w, "metrics", map[string]interface{}{
		"Title":     "Metrics",
		"PageTitle": "Agent Metrics",
		"Active":    "metrics",
		"User":      user,
	})
}

func (api *API) webAgentMetrics(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	user := auth.GetUserFromContext(r.Context())

	api.renderTemplate(w, "agent-metrics", map[string]interface{}{
		"Title":     "Agent Metrics",
		"PageTitle": "Agent Metrics",
		"Active":    "metrics",
		"AgentID":   agentID,
		"User":      user,
	})
}

func (api *API) loginPage(w http.ResponseWriter, r *http.Request) {
	// Check if already logged in
	sessionToken := auth.GetSessionFromRequest(r)
	if sessionToken != "" {
		_, err := api.authService.ValidateSession(r.Context(), sessionToken)
		if err == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}

	errorMsg := r.URL.Query().Get("error")
	
	// Render login page without base layout
	tmplPath := filepath.Join("templates", "pages", "login.html")
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"Title": "Login",
		"Error": errorMsg,
	}

	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, "Render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func (api *API) handleLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		var limitError *http.MaxBytesError
		if errors.As(err, &limitError) {
			http.Error(w, "Login request is too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Invalid login form", http.StatusBadRequest)
		return
	}
	username := r.PostForm.Get("username")
	password := r.PostForm.Get("password")

	if username == "" || password == "" {
		http.Redirect(w, r, "/login?error=missing_credentials", http.StatusSeeOther)
		return
	}

	// Authenticate
	session, user, err := api.authService.Login(
		r.Context(),
		username,
		password,
		remoteIP(r.RemoteAddr),
		r.UserAgent(),
	)

	if err != nil {
		log.Printf("Login failed for user %s: %v", username, err)
		http.Redirect(w, r, "/login?error=invalid_credentials", http.StatusSeeOther)
		return
	}

	// Set session cookie
	auth.SetSessionCookie(w, r, session.SessionToken, session.ExpiresAt)

	// Log audit event
	log.Printf("User %s (%s) logged in successfully", user.Username, user.Role)

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (api *API) handleLogout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sessionToken := auth.GetSessionFromRequest(r)
	if sessionToken != "" {
		if err := api.authService.Logout(r.Context(), sessionToken); err != nil {
			http.Error(w, "Failed to end session", http.StatusInternalServerError)
			return
		}
	}

	auth.ClearSessionCookie(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (api *API) handleProfile(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	// Load organizations for dropdown
	orgs, _ := api.db.ListOrganizations(r.Context(), user.TenantID)

	data := map[string]interface{}{
		"PageTitle":     "Profile",
		"Active":        "profile",
		"User":          user,
		"Organizations": orgs,
	}

	if r.Method == http.MethodPost {
		// Parse form
		if err := r.ParseForm(); err != nil {
			data["Error"] = "Invalid form data"
			api.renderTemplate(w, "profile", data)
			return
		}

		email := r.FormValue("email")
		firstName := r.FormValue("first_name")
		lastName := r.FormValue("last_name")
		organizationID := r.FormValue("organization_id")

		// Validate email
		if email == "" {
			data["Error"] = "Email is required"
			api.renderTemplate(w, "profile", data)
			return
		}

		// Convert empty strings to nil
		var firstNamePtr, lastNamePtr, organizationIDPtr *string
		if firstName != "" {
			firstNamePtr = &firstName
		}
		if lastName != "" {
			lastNamePtr = &lastName
		}
		if organizationID != "" {
			organizationIDPtr = &organizationID
		}

		// Update profile
		if err := api.db.UpdateUserProfile(r.Context(), user.ID, &email, firstNamePtr, lastNamePtr, organizationIDPtr); err != nil {
			log.Printf("Error updating profile: %v", err)
			data["Error"] = "Failed to update profile"
			api.renderTemplate(w, "profile", data)
			return
		}

		// Fetch updated user
		updatedUser, err := api.db.GetUserByID(r.Context(), user.ID)
		if err == nil {
			data["User"] = updatedUser
		}

		data["Success"] = true
	}

	api.renderTemplate(w, "profile", data)
}

func (api *API) handleSettings(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	data := map[string]interface{}{
		"PageTitle": "Settings",
		"Active":    "settings",
		"User":      user,
	}

	if r.Method == http.MethodPost {
		// Parse form
		if err := r.ParseForm(); err != nil {
			data["Error"] = "Invalid form data"
			api.renderTemplate(w, "settings", data)
			return
		}

		currentPassword := r.FormValue("current_password")
		newPassword := r.FormValue("new_password")
		confirmPassword := r.FormValue("confirm_password")

		// Validate
		if currentPassword == "" || newPassword == "" || confirmPassword == "" {
			data["Error"] = "All fields are required"
			api.renderTemplate(w, "settings", data)
			return
		}

		if newPassword != confirmPassword {
			data["Error"] = "New password and confirmation do not match"
			api.renderTemplate(w, "settings", data)
			return
		}

		if len(newPassword) < 6 {
			data["Error"] = "Password must be at least 6 characters"
			api.renderTemplate(w, "settings", data)
			return
		}

		// Verify current password
		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)); err != nil {
			data["Error"] = "Current password is incorrect"
			api.renderTemplate(w, "settings", data)
			return
		}

		// Hash new password
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			log.Printf("Error hashing password: %v", err)
			data["Error"] = "Failed to update password"
			api.renderTemplate(w, "settings", data)
			return
		}

		// Update password
		if err := api.db.UpdateUserPassword(r.Context(), user.ID, string(hashedPassword)); err != nil {
			log.Printf("Error updating password: %v", err)
			data["Error"] = "Failed to update password"
			api.renderTemplate(w, "settings", data)
			return
		}

		data["Success"] = true
	}

	api.renderTemplate(w, "settings", data)
}

func (api *API) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	// Delete all sessions for this user
	if err := api.db.DeleteUserSessions(r.Context(), user.ID); err != nil {
		log.Printf("Error deleting user sessions: %v", err)
		http.Error(w, "Failed to end sessions", http.StatusInternalServerError)
		return
	}

	// Clear cookie
	auth.ClearSessionCookie(w, r)

	// Redirect to login
	http.Redirect(w, r, "/login?message=all_sessions_logged_out", http.StatusSeeOther)
}

func (api *API) handleAPIKeys(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil || user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	keys, err := api.db.ListAPIKeys(r.Context())
	if err != nil {
		log.Printf("Error listing API keys: %v", err)
		http.Error(w, "Failed to list API keys", http.StatusInternalServerError)
		return
	}

	// Mask keys for security
	for _, key := range keys {
		if len(key.Key) > 12 {
			key.Key = key.Key[:8] + "..." + key.Key[len(key.Key)-4:]
		}
	}

	data := map[string]interface{}{
		"PageTitle": "API Keys",
		"Active":    "api-keys",
		"User":      user,
		"APIKeys":   keys,
	}

	// Handle query parameters
	if newKey := r.URL.Query().Get("newkey"); newKey != "" {
		data["NewKey"] = newKey
	}
	if success := r.URL.Query().Get("success"); success != "" {
		data["Success"] = "API key revoked successfully"
	}
	if errorMsg := r.URL.Query().Get("error"); errorMsg != "" {
		data["Error"] = "Operation failed: " + errorMsg
	}

	api.renderTemplate(w, "api-keys", data)
}

func (api *API) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		log.Printf("CreateAPIKey: user is nil")
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	// Check if user is admin or org_admin
	isOrgAdmin := false
	var allowedOrgIDs []string
	if user.Role != "admin" {
		userOrgs, err := api.db.GetUserOrganizations(r.Context(), user.ID)
		if err != nil {
			log.Printf("CreateAPIKey: failed to get user orgs for %s: %v", user.Username, err)
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		log.Printf("CreateAPIKey: user %s has %d organizations", user.Username, len(userOrgs))
		for _, uo := range userOrgs {
			if uo.Role == "org_admin" {
				isOrgAdmin = true
				allowedOrgIDs = append(allowedOrgIDs, uo.OrganizationID)
			}
		}
		log.Printf("CreateAPIKey: user %s isOrgAdmin=%v, allowedOrgIDs=%d", user.Username, isOrgAdmin, len(allowedOrgIDs))
		if !isOrgAdmin {
			log.Printf("CreateAPIKey: user %s is not org_admin", user.Username)
			http.Redirect(w, r, "/settings?error=permission_denied#apikeys", http.StatusSeeOther)
			return
		}
	}

	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/settings?error=invalid_form", http.StatusSeeOther)
		return
	}

	name := r.FormValue("name")
	description := r.FormValue("description")
	orgID := r.FormValue("organization_id")

	if name == "" {
		http.Redirect(w, r, "/settings?error=name_required", http.StatusSeeOther)
		return
	}

	// Org admins must specify organization and it must be one they manage
	if user.Role != "admin" {
		if orgID == "" {
			http.Redirect(w, r, "/settings?error=org_required", http.StatusSeeOther)
			return
		}
		// Check if org_admin has access to this organization
		hasAccess := false
		for _, allowedID := range allowedOrgIDs {
			if allowedID == orgID {
				hasAccess = true
				break
			}
		}
		if !hasAccess {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
	}

	// Generate secure API key
	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		log.Printf("Error generating API key: %v", err)
		http.Redirect(w, r, "/settings?error=generation_failed", http.StatusSeeOther)
		return
	}
	apiKey := "ak_" + base64.URLEncoding.EncodeToString(keyBytes)

	newKey := &database.APIKey{
		TenantID:    user.TenantID,
		Key:         apiKey,
		Name:        name,
		Description: description,
		Status:      "active",
		CreatedBy:   user.ID,
	}

	// Set organization if specified
	if orgID != "" {
		newKey.OrganizationID = &orgID
	}

	if err := api.db.CreateAPIKey(r.Context(), newKey); err != nil {
		log.Printf("Error creating API key: %v", err)
		http.Redirect(w, r, "/settings?error=creation_failed", http.StatusSeeOther)
		return
	}

	// Redirect with new key to display once
	http.Redirect(w, r, "/settings?newkey="+apiKey, http.StatusSeeOther)
}

func (api *API) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil || user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/api-keys", http.StatusSeeOther)
		return
	}

	keyID := chi.URLParam(r, "id")
	if keyID == "" {
		http.Redirect(w, r, "/api-keys?error=invalid_key_id", http.StatusSeeOther)
		return
	}

	if err := api.db.RevokeAPIKey(r.Context(), keyID); err != nil {
		log.Printf("Error revoking API key: %v", err)
		http.Redirect(w, r, "/api-keys?error=revoke_failed", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/api-keys?success=key_revoked", http.StatusSeeOther)
}

func (api *API) renderTemplate(w http.ResponseWriter, page string, data interface{}) {
	tmplPath := filepath.Join("templates", "layout", "base.html")
	pagePath := filepath.Join("templates", "pages", page+".html")
	
	// Load all partial templates
	partials, err := filepath.Glob(filepath.Join("templates", "partials", "*.html"))
	if err != nil {
		log.Printf("Warning: Could not load partials: %v", err)
		partials = []string{}
	}
	
	// Combine all template files
	files := []string{tmplPath, pagePath}
	files = append(files, partials...)
	
	log.Printf("📄 Loading templates: %v", files)

	// Create template with custom functions
	tmpl := template.New("base.html").Funcs(template.FuncMap{
		"toJSON": func(v interface{}) string {
			b, err := json.Marshal(v)
			if err != nil {
				return "[]"
			}
			return string(b)
		},
		"len": func(v interface{}) int {
			if v == nil {
				return 0
			}
			switch val := v.(type) {
			case []interface{}:
				return len(val)
			case []*database.Organization:
				return len(val)
			case []*database.User:
				return len(val)
			case []*database.APIKey:
				return len(val)
			case []*database.Session:
				return len(val)
			default:
				return 0
			}
		},
	})

	tmpl, err = tmpl.ParseFiles(files...)
	if err != nil {
		log.Printf("❌ Template parse error: %v", err)
		http.Error(w, "Template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	
	log.Printf("✅ Templates parsed successfully")

	if err := tmpl.ExecuteTemplate(w, "base", data); err != nil {
		log.Printf("❌ Template execute error: %v", err)
		http.Error(w, "Render error: "+err.Error(), http.StatusInternalServerError)
	} else {
		log.Printf("✅ Template executed successfully for page: %s", page)
	}
}
