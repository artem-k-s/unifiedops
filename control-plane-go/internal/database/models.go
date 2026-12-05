package database

import (
	"time"
)

// User represents a user in the system
type User struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenant_id"`
	Username         string     `json:"username"`
	Email            string     `json:"email"`
	FirstName        *string    `json:"first_name,omitempty"`
	LastName         *string    `json:"last_name,omitempty"`
	Organization     *string    `json:"organization,omitempty"` // Deprecated: kept for backward compatibility
	OrganizationID   *string    `json:"organization_id,omitempty"`
	OrganizationName *string    `json:"organization_name,omitempty"` // For display (from JOIN)
	PasswordHash     string     `json:"-"` // Never send password hash to client
	Role             string     `json:"role"`
	Status           string     `json:"status"`
	LastLogin        *time.Time `json:"last_login,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// Organization represents an organization within a tenant
type Organization struct {
	ID          string     `json:"id"`
	TenantID    string     `json:"tenant_id"`
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	Description *string    `json:"description,omitempty"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Session represents a user session
type Session struct {
	ID           string     `json:"id"`
	UserID       string     `json:"user_id"`
	SessionToken string     `json:"session_token"`
	IPAddress    *string    `json:"ip_address,omitempty"` // Nullable for INET type
	UserAgent    *string    `json:"user_agent,omitempty"` // Nullable
	ExpiresAt    time.Time  `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	LastActivity time.Time  `json:"last_activity"`
}

// APIKey represents an agent API key
type APIKey struct {
	ID             string     `json:"id"`
	TenantID       string     `json:"tenant_id"`
	OrganizationID *string    `json:"organization_id,omitempty"`
	Key            string     `json:"key,omitempty"`
	Name           string     `json:"name"`
	Description    string     `json:"description,omitempty"`
	Status         string     `json:"status"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	CreatedBy      string     `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
}

// UserOrganization represents user membership in an organization with a role
type UserOrganization struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	OrganizationID string    `json:"organization_id"`
	Role           string    `json:"role"` // super_admin, org_admin, org_user, org_viewer
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// UserWithOrganizations represents a user with all their organization memberships
type UserWithOrganizations struct {
	User
	Organizations []UserOrganizationDetail `json:"organizations"`
}

// UserOrganizationDetail includes organization details with the user's role
type UserOrganizationDetail struct {
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name"`
	OrganizationSlug string `json:"organization_slug"`
	Role             string `json:"role"`
	Status           string `json:"status"`
}
