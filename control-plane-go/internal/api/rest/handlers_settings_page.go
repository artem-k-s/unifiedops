package rest

import (
	"log"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
)

// handleSettingsPage renders the new unified settings page with tabs
func (api *API) handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	// Get user's organizations with roles
	userOrgs, err := api.db.GetUserOrganizations(r.Context(), user.ID)
	if err != nil {
		log.Printf("Error getting user organizations: %v", err)
		userOrgs = []*database.UserOrganization{}
	}

	// Check if user is org_admin in any organization
	isOrgAdmin := false
	orgAdminOrgIDs := []string{}
	for _, uo := range userOrgs {
		if uo.Role == "org_admin" && uo.OrganizationID != "" {
			isOrgAdmin = true
			orgAdminOrgIDs = append(orgAdminOrgIDs, uo.OrganizationID)
		}
	}

	// Get organizations for dropdowns
	var orgs []*database.Organization
	if user.Role == "admin" {
		// Global admin sees all organizations
		orgs, err = api.db.ListOrganizations(r.Context(), user.TenantID)
		if err != nil {
			log.Printf("Error listing organizations: %v", err)
			orgs = []*database.Organization{}
		}
	} else {
		// Regular users and org_admins see only their organizations
		for _, uo := range userOrgs {
			org, err := api.db.GetOrganizationByID(r.Context(), uo.OrganizationID)
			if err == nil {
				orgs = append(orgs, org)
			}
		}
	}

	// Get all users (global admin sees all, org_admin sees users from their orgs)
	var users []*database.User
	if user.Role == "admin" {
		users, err = api.db.ListUsers(r.Context())
		if err != nil {
			log.Printf("Error listing users: %v", err)
		}
	} else if isOrgAdmin && len(orgAdminOrgIDs) > 0 {
		// Org admins see users from their organizations
		users, err = api.db.ListUsersByOrganizations(r.Context(), orgAdminOrgIDs)
		if err != nil {
			log.Printf("Error listing users for org admin: %v", err)
		}
	}

	// Create organization ID to name map for API Keys display
	orgMap := make(map[string]string)
	for _, org := range orgs {
		orgMap[org.ID] = org.Name
	}

	// Get API keys (global admin sees all, org_admin sees only their orgs' keys)
	var apiKeys []*database.APIKey
	if user.Role == "admin" {
		apiKeys, err = api.db.ListAPIKeys(r.Context())
		if err != nil {
			log.Printf("Error listing API keys: %v", err)
		}
	} else if isOrgAdmin && len(orgAdminOrgIDs) > 0 {
		// Org admins see API keys for their organizations
		apiKeys, err = api.db.ListAPIKeysByOrganizations(r.Context(), orgAdminOrgIDs)
		if err != nil {
			log.Printf("Error listing API keys for org admin: %v", err)
		}
	}

	// Add organization names to API keys for display
	type APIKeyWithOrg struct {
		*database.APIKey
		OrganizationName string
	}
	apiKeysWithOrg := []APIKeyWithOrg{}
	for _, key := range apiKeys {
		orgName := "Global"
		if key.OrganizationID != nil && *key.OrganizationID != "" {
			if name, ok := orgMap[*key.OrganizationID]; ok {
				orgName = name
			} else {
				orgName = "Org Scoped"
			}
		}
		apiKeysWithOrg = append(apiKeysWithOrg, APIKeyWithOrg{
			APIKey:           key,
			OrganizationName: orgName,
		})
	}

	// Get user sessions
	// TODO: Implement session listing
	sessions := []*database.Session{}

	data := map[string]interface{}{
		"PageTitle":     "Settings",
		"Active":        "settings",
		"User":          user,
		"Organizations": orgs,
		"Users":         users,
		"APIKeys":       apiKeysWithOrg,
		"Sessions":      sessions,
		"IsOrgAdmin":    isOrgAdmin,
		"UserOrgs":      userOrgs,
		"OrgMap":        orgMap,
	}

	// Check for success/error messages
	if success := r.URL.Query().Get("success"); success != "" {
		data["Success"] = getSuccessMessage(success)
	}
	if errMsg := r.URL.Query().Get("error"); errMsg != "" {
		data["Error"] = getErrorMessage(errMsg)
	}

	api.renderTemplate(w, "settings_new", data)
}

func getSuccessMessage(key string) string {
	messages := map[string]string{
		"profile_updated":   "Profile updated successfully",
		"password_changed":  "Password changed successfully",
		"user_created":      "User created successfully",
		"user_updated":      "User updated successfully",
		"user_deleted":      "User deleted successfully",
		"org_created":       "Organization created successfully",
		"org_updated":       "Organization updated successfully",
		"org_deleted":       "Organization deleted successfully",
		"apikey_created":    "API key created successfully",
		"apikey_revoked":    "API key revoked successfully",
		"session_revoked":   "Session revoked successfully",
		"sessions_cleared":  "All other sessions logged out",
	}
	if msg, ok := messages[key]; ok {
		return msg
	}
	return "Operation completed successfully"
}

func getErrorMessage(key string) string {
	messages := map[string]string{
		"invalid_form":          "Invalid form data",
		"missing_fields":        "Required fields are missing",
		"create_failed":         "Failed to create resource",
		"update_failed":         "Failed to update resource",
		"delete_failed":         "Failed to delete resource",
		"wrong_password":        "Current password is incorrect",
		"password_mismatch":     "Passwords do not match",
		"user_exists":           "User already exists",
		"email_exists":          "Email already exists",
		"org_required":          "Organization is required",
		"permission_denied":     "Permission denied",
		"cannot_delete_self":    "You cannot delete your own account",
		"cannot_delete_admin":   "Cannot delete the main admin user",
	}
	if msg, ok := messages[key]; ok {
		return msg
	}
	return "An error occurred"
}


// handleChangePassword handles password change requests
func (api *API) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement password change
	http.Redirect(w, r, "/settings?error=not_implemented", http.StatusSeeOther)
}

// handleRevokeSession revokes a specific session
func (api *API) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement session revocation
	http.Redirect(w, r, "/settings#security?error=not_implemented", http.StatusSeeOther)
}

// handleSettingsUsersPage handles access to the users management page with RBAC
func (api *API) handleSettingsUsersPage(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	// Get user's organizations with roles
	userOrgs, err := api.db.GetUserOrganizations(r.Context(), user.ID)
	if err != nil {
		log.Printf("Error getting user organizations: %v", err)
		userOrgs = []*database.UserOrganization{}
	}

	// Check if user is org_admin in any organization
	isOrgAdmin := false
	for _, uo := range userOrgs {
		if uo.Role == "org_admin" && uo.OrganizationID != "" {
			isOrgAdmin = true
			break
		}
	}

	// RBAC: Only admin and org_admin can access user management
	if user.Role != "admin" && !isOrgAdmin {
		http.Error(w, "Forbidden: You don't have permission to manage users", http.StatusForbidden)
		return
	}

	// Redirect to settings page with users tab
	http.Redirect(w, r, "/settings#users", http.StatusSeeOther)
}
