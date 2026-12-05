package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	ErrTenantAlreadyHasAdmin = errors.New("tenant already has an active administrator")
	ErrBootstrapUsernameUsed = errors.New("choose a username that does not exist")
)

// BootstrapAdmin creates the first active local administrator for a tenant.
func (db *Database) BootstrapAdmin(ctx context.Context, tenantID, username, email, passwordHash string) error {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Bootstrap is an infrequent maintenance operation. Serialize it with user
	// changes so two operators cannot race to create the first administrator.
	if _, err := tx.Exec(ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}

	var hasAdmin, usernameUsed bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE tenant_id = $1 AND role = 'admin' AND status = 'active'),
		       EXISTS (SELECT 1 FROM users WHERE username = $2)
	`, tenantID, username).Scan(&hasAdmin, &usernameUsed)
	if err != nil {
		return err
	}
	if hasAdmin {
		return ErrTenantAlreadyHasAdmin
	}
	if usernameUsed {
		return ErrBootstrapUsernameUsed
	}

	var userID string
	query := `
		WITH created AS (
			INSERT INTO users (tenant_id, username, email, password_hash, role)
			SELECT id, $2, $3, $4, 'admin' FROM tenants WHERE id = $1 AND status = 'active'
			RETURNING id, tenant_id
		)
		INSERT INTO audit_log (event_type, actor, user_id, tenant_id, resource_type,
		                       resource_id, action, status, message)
		SELECT 'system_event', 'bootstrap', id, tenant_id, 'user', id::text,
		       'bootstrap_admin', 'success', 'Initial administrator created'
		FROM created
		RETURNING user_id
	`
	if err := tx.QueryRow(ctx, query, tenantID, username, email, passwordHash).Scan(&userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("active tenant not found")
		}
		return err
	}
	return tx.Commit(ctx)
}
