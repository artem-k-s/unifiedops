package rest

import (
	"log"
	"net/http"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
)

// handleCreateUser creates a new user
// Global admin can create any user; Org admin can add users to their organizations
func (api *API) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	// Check if user is admin or org_admin
	isOrgAdmin := false
	var allowedOrgIDs []string
	if user.Role != "admin" {
		userOrgs, err := api.db.GetUserOrganizations(r.Context(), user.TenantID, user.ID)
		if err != nil {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		for _, uo := range userOrgs {
			if uo.Role == "org_admin" {
				isOrgAdmin = true
				allowedOrgIDs = append(allowedOrgIDs, uo.OrganizationID)
			}
		}
		if !isOrgAdmin {
			http.Error(w, "Forbidden: only admins can create users", http.StatusForbidden)
			return
		}
	}

	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/settings#users?error=invalid_form", http.StatusSeeOther)
		return
	}

	username := r.FormValue("username")
	email := r.FormValue("email")
	firstName := r.FormValue("first_name")
	lastName := r.FormValue("last_name")
	password := r.FormValue("password")
	passwordConfirm := r.FormValue("password_confirm")
	role := r.FormValue("role")
	orgID := r.FormValue("organization_id")
	orgRole := r.FormValue("org_role") // New field for organization role
	status := r.FormValue("status")

	// Validation
	if username == "" || email == "" || password == "" {
		http.Redirect(w, r, "/settings#users?error=missing_fields", http.StatusSeeOther)
		return
	}

	if password != passwordConfirm {
		http.Redirect(w, r, "/settings#users?error=password_mismatch", http.StatusSeeOther)
		return
	}

	// Org admin restrictions
	if isOrgAdmin {
		// Org admin must specify organization
		if orgID == "" {
			http.Redirect(w, r, "/settings#users?error=org_required", http.StatusSeeOther)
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
			http.Error(w, "Forbidden: you can only add users to your organizations", http.StatusForbidden)
			return
		}

		// Org admin can only create regular users (not global admins)
		if role == "admin" {
			http.Error(w, "Forbidden: organization admins cannot create global admins", http.StatusForbidden)
			return
		}

		// Default role for org admin created users
		if role == "" {
			role = "user"
		}

		// Organization role is required
		if orgRole == "" {
			orgRole = "org_user" // Default
		}
	}

	// Check if user already exists
	existingUser, _ := api.db.GetUserByUsername(r.Context(), username)
	if existingUser != nil {
		http.Redirect(w, r, "/settings#users?error=user_exists", http.StatusSeeOther)
		return
	}

	// Check if email already exists
	existingUserByEmail, _ := api.db.GetUserByEmail(r.Context(), email)
	if existingUserByEmail != nil {
		http.Redirect(w, r, "/settings#users?error=email_exists", http.StatusSeeOther)
		return
	}

	// Hash password
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("Error hashing password: %v", err)
		http.Redirect(w, r, "/settings#users?error=create_failed", http.StatusSeeOther)
		return
	}

	// Create user
	newUser := &database.User{
		TenantID:     user.TenantID,
		Username:     username,
		Email:        email,
		PasswordHash: string(passwordHash),
		Role:         role,
		Status:       status,
	}

	if firstName != "" {
		newUser.FirstName = &firstName
	}
	if lastName != "" {
		newUser.LastName = &lastName
	}
	if orgID != "" {
		newUser.OrganizationID = &orgID
	}

	if err := api.db.CreateUser(r.Context(), newUser); err != nil {
		log.Printf("Error creating user: %v", err)
		http.Redirect(w, r, "/settings#users?error=create_failed", http.StatusSeeOther)
		return
	}

	// Add user to organization with role (if specified)
	if orgID != "" && orgRole != "" {
		userOrg := &database.UserOrganization{
			UserID:         newUser.ID,
			OrganizationID: orgID,
			Role:           orgRole,
			Status:         "active",
		}
		if err := api.db.AddUserToOrganization(r.Context(), user.TenantID, userOrg); err != nil {
			log.Printf("Warning: user created but failed to add to organization: %v", err)
		}
	}

	http.Redirect(w, r, "/settings#users?success=user_created", http.StatusSeeOther)
}

// handleUpdateUser updates an existing user (admin only)
func (api *API) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil || user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/settings#users?error=invalid_form", http.StatusSeeOther)
		return
	}

	userID := r.FormValue("id")
	email := r.FormValue("email")
	firstName := r.FormValue("first_name")
	lastName := r.FormValue("last_name")
	role := r.FormValue("role")
	orgID := r.FormValue("organization_id")
	status := r.FormValue("status")
	newPassword := r.FormValue("password")

	if userID == "" || email == "" {
		http.Redirect(w, r, "/settings#users?error=missing_fields", http.StatusSeeOther)
		return
	}

	// Get existing user
	existingUser, err := api.db.GetUserByID(r.Context(), userID)
	if err != nil {
		log.Printf("Error getting user: %v", err)
		http.Redirect(w, r, "/settings#users?error=update_failed", http.StatusSeeOther)
		return
	}
	if existingUser.TenantID != user.TenantID {
		http.Redirect(w, r, "/settings#users?error=update_failed", http.StatusSeeOther)
		return
	}

	// Update fields
	existingUser.Email = email
	existingUser.Role = role
	existingUser.Status = status

	if firstName != "" {
		existingUser.FirstName = &firstName
	} else {
		existingUser.FirstName = nil
	}

	if lastName != "" {
		existingUser.LastName = &lastName
	} else {
		existingUser.LastName = nil
	}

	if orgID != "" {
		existingUser.OrganizationID = &orgID
	} else {
		existingUser.OrganizationID = nil
	}

	// Update password if provided
	if newPassword != "" {
		passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			log.Printf("Error hashing password: %v", err)
			http.Redirect(w, r, "/settings#users?error=update_failed", http.StatusSeeOther)
			return
		}
		existingUser.PasswordHash = string(passwordHash)
	}

	if err := api.db.UpdateUser(r.Context(), user.TenantID, existingUser); err != nil {
		log.Printf("Error updating user: %v", err)
		http.Redirect(w, r, "/settings#users?error=update_failed", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/settings#users?success=user_updated", http.StatusSeeOther)
}

// handleDeleteUser deletes a user (admin only)
func (api *API) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	if user == nil || user.Role != "admin" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	userID := chi.URLParam(r, "id")
	if userID == "" {
		http.Redirect(w, r, "/settings#users?error=missing_id", http.StatusSeeOther)
		return
	}

	// Prevent deleting yourself
	if userID == user.ID {
		http.Redirect(w, r, "/settings#users?error=cannot_delete_self", http.StatusSeeOther)
		return
	}

	// Get user to check if it's admin
	targetUser, err := api.db.GetUserByID(r.Context(), userID)
	if err != nil {
		log.Printf("Error getting user: %v", err)
		http.Redirect(w, r, "/settings#users?error=delete_failed", http.StatusSeeOther)
		return
	}
	if targetUser.TenantID != user.TenantID {
		http.Redirect(w, r, "/settings#users?error=delete_failed", http.StatusSeeOther)
		return
	}

	// Prevent deleting the main admin user
	if targetUser.Username == "admin" {
		http.Redirect(w, r, "/settings#users?error=cannot_delete_admin", http.StatusSeeOther)
		return
	}

	if err := api.db.DeleteUser(r.Context(), user.TenantID, userID); err != nil {
		log.Printf("Error deleting user: %v", err)
		http.Redirect(w, r, "/settings#users?error=delete_failed", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/settings#users?success=user_deleted", http.StatusSeeOther)
}
