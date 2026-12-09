package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	ErrUserNotFound    = errors.New("user not found")
	ErrSessionNotFound = errors.New("session not found")
	ErrAPIKeyNotFound  = errors.New("API key not found")
)

// GetUserByUsername retrieves a user by username
func (db *Database) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	query := `
		SELECT u.id, u.tenant_id, u.username, u.email, u.first_name, u.last_name, 
		       u.organization, u.organization_id, o.name as organization_name,
		       u.password_hash, u.role, u.status, u.last_login, u.created_at, u.updated_at
		FROM users u
		LEFT JOIN organizations o ON u.organization_id = o.id
		WHERE u.username = $1 AND u.status = 'active'
	`

	var user User
	err := db.Pool.QueryRow(ctx, query, username).Scan(
		&user.ID,
		&user.TenantID,
		&user.Username,
		&user.Email,
		&user.FirstName,
		&user.LastName,
		&user.Organization,
		&user.OrganizationID,
		&user.OrganizationName,
		&user.PasswordHash,
		&user.Role,
		&user.Status,
		&user.LastLogin,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	return &user, nil
}

// GetUserByEmail retrieves a user by email
func (db *Database) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	query := `
		SELECT u.id, u.tenant_id, u.username, u.email, u.first_name, u.last_name, 
		       u.organization, u.organization_id, o.name as organization_name,
		       u.password_hash, u.role, u.status, u.last_login, u.created_at, u.updated_at
		FROM users u
		LEFT JOIN organizations o ON u.organization_id = o.id
		WHERE u.email = $1
	`

	var user User
	err := db.Pool.QueryRow(ctx, query, email).Scan(
		&user.ID,
		&user.TenantID,
		&user.Username,
		&user.Email,
		&user.FirstName,
		&user.LastName,
		&user.Organization,
		&user.OrganizationID,
		&user.OrganizationName,
		&user.PasswordHash,
		&user.Role,
		&user.Status,
		&user.LastLogin,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	return &user, nil
}

// GetUserByID retrieves a user by ID
func (db *Database) GetUserByID(ctx context.Context, userID string) (*User, error) {
	query := `
		SELECT u.id, u.tenant_id, u.username, u.email, u.first_name, u.last_name,
		       u.organization, u.organization_id, o.name as organization_name,
		       u.password_hash, u.role, u.status, u.last_login, u.created_at, u.updated_at
		FROM users u
		LEFT JOIN organizations o ON u.organization_id = o.id
		WHERE u.id = $1
	`

	var user User
	err := db.Pool.QueryRow(ctx, query, userID).Scan(
		&user.ID,
		&user.TenantID,
		&user.Username,
		&user.Email,
		&user.FirstName,
		&user.LastName,
		&user.Organization,
		&user.OrganizationID,
		&user.OrganizationName,
		&user.PasswordHash,
		&user.Role,
		&user.Status,
		&user.LastLogin,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	return &user, nil
}

// UpdateUserLastLogin updates user's last login timestamp
func (db *Database) UpdateUserLastLogin(ctx context.Context, userID string) error {
	query := `
		UPDATE users
		SET last_login = NOW(), updated_at = NOW()
		WHERE id = $1
	`

	_, err := db.Pool.Exec(ctx, query, userID)
	return err
}

// CreateSession creates a new session
func (db *Database) CreateSession(ctx context.Context, session *Session) error {
	query := `
		INSERT INTO sessions (user_id, session_token, ip_address, user_agent, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, last_activity
	`

	err := db.Pool.QueryRow(ctx, query,
		session.UserID,
		session.SessionToken,
		session.IPAddress,
		session.UserAgent,
		session.ExpiresAt,
	).Scan(&session.ID, &session.CreatedAt, &session.LastActivity)

	return err
}

// GetSessionByToken retrieves a session by token
func (db *Database) GetSessionByToken(ctx context.Context, token string) (*Session, error) {
	query := `
		SELECT id, user_id, session_token, 
		       ip_address::text as ip_address, 
		       user_agent, 
		       expires_at, created_at, last_activity
		FROM sessions
		WHERE session_token = $1
	`

	var session Session
	var ipAddress, userAgent *string
	
	err := db.Pool.QueryRow(ctx, query, token).Scan(
		&session.ID,
		&session.UserID,
		&session.SessionToken,
		&ipAddress,
		&userAgent,
		&session.ExpiresAt,
		&session.CreatedAt,
		&session.LastActivity,
	)

	session.IPAddress = ipAddress
	session.UserAgent = userAgent

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}

	return &session, nil
}

// UpdateUserProfile updates a user's profile and optional organization within the same tenant.
func (db *Database) UpdateUserProfile(ctx context.Context, tenantID, userID string, email, firstName, lastName *string, organizationID *string) error {
	query := `
		UPDATE users
		SET email = COALESCE($2, email),
		    first_name = $3,
		    last_name = $4,
		    organization_id = $5,
		    updated_at = NOW()
		WHERE id = $1 AND tenant_id = $6
		  AND ($5::uuid IS NULL OR EXISTS (
			SELECT 1 FROM organizations WHERE id = $5 AND tenant_id = $6
		  ))
	`

	result, err := db.Pool.Exec(ctx, query, userID, email, firstName, lastName, organizationID, tenantID)
	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// UpdateUserPassword updates user password
func (db *Database) UpdateUserPassword(ctx context.Context, userID, passwordHash string) error {
	query := `
		UPDATE users
		SET password_hash = $2,
		    updated_at = NOW()
		WHERE id = $1
	`

	_, err := db.Pool.Exec(ctx, query, userID, passwordHash)
	return err
}

// UpdateSessionActivity updates session's last activity timestamp
func (db *Database) UpdateSessionActivity(ctx context.Context, token string) error {
	query := `
		UPDATE sessions
		SET last_activity = NOW()
		WHERE session_token = $1
	`

	_, err := db.Pool.Exec(ctx, query, token)
	return err
}

// DeleteSession deletes a session (logout)
func (db *Database) DeleteSession(ctx context.Context, token string) error {
	query := `DELETE FROM sessions WHERE session_token = $1`
	_, err := db.Pool.Exec(ctx, query, token)
	return err
}

// DeleteUserSessions deletes all sessions for a user
func (db *Database) DeleteUserSessions(ctx context.Context, userID string) error {
	query := `DELETE FROM sessions WHERE user_id = $1`
	_, err := db.Pool.Exec(ctx, query, userID)
	return err
}

// CleanupExpiredSessions removes expired sessions
func (db *Database) CleanupExpiredSessions(ctx context.Context) error {
	query := `DELETE FROM sessions WHERE expires_at < NOW()`
	_, err := db.Pool.Exec(ctx, query)
	return err
}

// ListUsers retrieves users and their primary organization within the given tenant.
func (db *Database) ListUsers(ctx context.Context, tenantID string) ([]*User, error) {
	query := `
		SELECT 
			u.id, u.tenant_id, u.username, u.email, u.role, u.status, 
			u.last_login, u.created_at, u.updated_at,
			o.name as organization_name
		FROM users u
		LEFT JOIN user_organizations uo ON u.id = uo.user_id AND uo.is_primary = true
		LEFT JOIN organizations o ON uo.organization_id = o.id AND o.tenant_id = u.tenant_id
		WHERE u.tenant_id = $1
		ORDER BY u.created_at DESC
	`

	rows, err := db.Pool.Query(ctx, query, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		var user User
		err := rows.Scan(
			&user.ID,
			&user.TenantID,
			&user.Username,
			&user.Email,
			&user.Role,
			&user.Status,
			&user.LastLogin,
			&user.CreatedAt,
			&user.UpdatedAt,
			&user.OrganizationName,
		)
		if err != nil {
			return nil, err
		}
		users = append(users, &user)
	}

	return users, rows.Err()
}

// ListUsersByOrganizations retrieves users from specific organizations (for org_admin)
func (db *Database) ListUsersByOrganizations(ctx context.Context, orgIDs []string) ([]*User, error) {
	query := `
		SELECT DISTINCT
			u.id, u.tenant_id, u.username, u.email, u.role, u.status, 
			u.last_login, u.created_at, u.updated_at,
			CASE WHEN uo.is_primary THEN o.name END AS organization_name
		FROM users u
		INNER JOIN user_organizations uo ON u.id = uo.user_id
		JOIN organizations o ON o.id = uo.organization_id AND o.tenant_id = u.tenant_id
		WHERE uo.organization_id::text = ANY($1)
		ORDER BY u.created_at DESC
	`

	rows, err := db.Pool.Query(ctx, query, orgIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		var user User
		err := rows.Scan(
			&user.ID,
			&user.TenantID,
			&user.Username,
			&user.Email,
			&user.Role,
			&user.Status,
			&user.LastLogin,
			&user.CreatedAt,
			&user.UpdatedAt,
			&user.OrganizationName,
		)
		if err != nil {
			return nil, err
		}
		users = append(users, &user)
	}

	return users, rows.Err()
}

// CreateUser creates a new user
func (db *Database) CreateUser(ctx context.Context, user *User) error {
	query := `
		INSERT INTO users (tenant_id, username, email, first_name, last_name, 
		                   organization_id, password_hash, role, status)
		SELECT $1::uuid, $2, $3, $4, $5, $6::uuid, $7, $8, $9
		WHERE $6::uuid IS NULL OR EXISTS (
			SELECT 1 FROM organizations WHERE id = $6 AND tenant_id = $1
		)
		RETURNING id, created_at, updated_at
	`

	err := db.Pool.QueryRow(ctx, query,
		user.TenantID,
		user.Username,
		user.Email,
		user.FirstName,
		user.LastName,
		user.OrganizationID,
		user.PasswordHash,
		user.Role,
		user.Status,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)

	return err
}

// UpdateUser updates a user and optional organization within the same tenant.
func (db *Database) UpdateUser(ctx context.Context, tenantID string, user *User) error {
	query := `
		UPDATE users
		SET email = $2,
		    first_name = $3,
		    last_name = $4,
		    organization_id = $5,
		    password_hash = $6,
		    role = $7,
		    status = $8,
		    updated_at = NOW()
		WHERE id = $1 AND tenant_id = $9
		  AND ($5::uuid IS NULL OR EXISTS (
			SELECT 1 FROM organizations WHERE id = $5 AND tenant_id = $9
		  ))
	`

	result, err := db.Pool.Exec(ctx, query,
		user.ID,
		user.Email,
		user.FirstName,
		user.LastName,
		user.OrganizationID,
		user.PasswordHash,
		user.Role,
		user.Status,
		tenantID,
	)

	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// DeleteUser deletes a user and their cascading memberships within the given tenant.
func (db *Database) DeleteUser(ctx context.Context, tenantID, userID string) error {
	query := `DELETE FROM users WHERE id = $1 AND tenant_id = $2`
	result, err := db.Pool.Exec(ctx, query, userID, tenantID)
	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// GetUserOrganizations returns memberships within the given tenant.
func (db *Database) GetUserOrganizations(ctx context.Context, tenantID, userID string) ([]*UserOrganization, error) {
	query := `
		SELECT uo.id, uo.user_id, uo.organization_id, uo.role, uo.status, uo.created_at, uo.updated_at
		FROM user_organizations uo
		JOIN users u ON u.id = uo.user_id
		JOIN organizations o ON o.id = uo.organization_id AND o.tenant_id = u.tenant_id
		WHERE uo.user_id = $1 AND u.tenant_id = $2
		ORDER BY uo.created_at DESC
	`

	rows, err := db.Pool.Query(ctx, query, userID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var userOrgs []*UserOrganization
	for rows.Next() {
		var uo UserOrganization
		err := rows.Scan(
			&uo.ID,
			&uo.UserID,
			&uo.OrganizationID,
			&uo.Role,
			&uo.Status,
			&uo.CreatedAt,
			&uo.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		userOrgs = append(userOrgs, &uo)
	}

	return userOrgs, rows.Err()
}

// AddUserToOrganization assigns a role when both records belong to the given tenant.
func (db *Database) AddUserToOrganization(ctx context.Context, tenantID string, userOrg *UserOrganization) error {
	query := `
		INSERT INTO user_organizations (user_id, organization_id, role, status)
		SELECT u.id, o.id, $3, $4
		FROM users u
		JOIN organizations o ON o.tenant_id = u.tenant_id
		WHERE u.id = $1 AND o.id = $2 AND u.tenant_id = $5
		ON CONFLICT (user_id, organization_id) DO UPDATE
		SET role = $3, status = $4, updated_at = NOW()
		RETURNING id, created_at, updated_at
	`

	err := db.Pool.QueryRow(ctx, query,
		userOrg.UserID,
		userOrg.OrganizationID,
		userOrg.Role,
		userOrg.Status,
		tenantID,
	).Scan(&userOrg.ID, &userOrg.CreatedAt, &userOrg.UpdatedAt)

	return err
}

// UpdateUserOrganizationRole updates the role of a user in an organization
func (db *Database) UpdateUserOrganizationRole(ctx context.Context, tenantID, userID, orgID, role string) error {
	query := `
		UPDATE user_organizations uo
		SET role = $3, updated_at = NOW()
		FROM users u, organizations o
		WHERE uo.user_id = $1 AND uo.organization_id = $2
		  AND u.id = uo.user_id AND o.id = uo.organization_id
		  AND u.tenant_id = $4 AND o.tenant_id = $4
	`

	result, err := db.Pool.Exec(ctx, query, userID, orgID, role, tenantID)
	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// RemoveUserFromOrganization removes a user from an organization
func (db *Database) RemoveUserFromOrganization(ctx context.Context, tenantID, userID, orgID string) error {
	query := `
		DELETE FROM user_organizations uo
		USING users u, organizations o
		WHERE uo.user_id = $1 AND uo.organization_id = $2
		  AND u.id = uo.user_id AND o.id = uo.organization_id
		  AND u.tenant_id = $3 AND o.tenant_id = $3
	`
	result, err := db.Pool.Exec(ctx, query, userID, orgID, tenantID)
	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// GetUserOrganizationIDs returns all organization IDs that a user has access to
func (db *Database) GetUserOrganizationIDs(ctx context.Context, userID string) ([]string, error) {
	query := `
		SELECT uo.organization_id
		FROM user_organizations uo
		JOIN users u ON u.id = uo.user_id
		JOIN organizations o ON o.id = uo.organization_id AND o.tenant_id = u.tenant_id
		WHERE uo.user_id = $1 AND uo.status = 'active'
	`

	rows, err := db.Pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orgIDs []string
	for rows.Next() {
		var orgID string
		if err := rows.Scan(&orgID); err != nil {
			return nil, err
		}
		orgIDs = append(orgIDs, orgID)
	}

	return orgIDs, rows.Err()
}
