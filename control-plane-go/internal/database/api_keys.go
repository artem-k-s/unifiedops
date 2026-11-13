package database

import (
	"context"
)

// GetActiveAPIKeys retrieves all active API keys
func (db *Database) GetActiveAPIKeys(ctx context.Context) ([]*APIKey, error) {
	query := `
		SELECT id, tenant_id, key, name, description, status, expires_at, created_by, created_at, last_used_at
		FROM api_keys
		WHERE status = 'active' AND (expires_at IS NULL OR expires_at > NOW())
		ORDER BY created_at DESC
	`

	rows, err := db.Pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []*APIKey
	for rows.Next() {
		var key APIKey
		err := rows.Scan(
			&key.ID,
			&key.TenantID,
			&key.Key,
			&key.Name,
			&key.Description,
			&key.Status,
			&key.ExpiresAt,
			&key.CreatedBy,
			&key.CreatedAt,
			&key.LastUsedAt,
		)
		if err != nil {
			return nil, err
		}
		keys = append(keys, &key)
	}

	return keys, rows.Err()
}

// UpdateAPIKeyLastUsed updates the last_used_at timestamp
func (db *Database) UpdateAPIKeyLastUsed(ctx context.Context, keyID string) error {
	query := `
		UPDATE api_keys
		SET last_used_at = NOW()
		WHERE id = $1
	`
	_, err := db.Pool.Exec(ctx, query, keyID)
	return err
}

// CreateAPIKey creates a new API key
func (db *Database) CreateAPIKey(ctx context.Context, key *APIKey) error {
	query := `
		INSERT INTO api_keys (tenant_id, organization_id, key, name, description, status, expires_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at
	`

	err := db.Pool.QueryRow(ctx, query,
		key.TenantID,
		key.OrganizationID,
		key.Key,
		key.Name,
		key.Description,
		key.Status,
		key.ExpiresAt,
		key.CreatedBy,
	).Scan(&key.ID, &key.CreatedAt)

	return err
}

// RevokeAPIKey deactivates an API key
func (db *Database) RevokeAPIKey(ctx context.Context, keyID string) error {
	query := `
		UPDATE api_keys
		SET status = 'revoked'
		WHERE id = $1
	`
	_, err := db.Pool.Exec(ctx, query, keyID)
	return err
}

// ListAPIKeys retrieves all API keys (for admin)
func (db *Database) ListAPIKeys(ctx context.Context) ([]*APIKey, error) {
	query := `
		SELECT ak.id, ak.tenant_id, COALESCE(ak.organization_id::text, ''), ak.key, ak.name, ak.description, 
		       ak.status, ak.expires_at, ak.created_by, ak.created_at, ak.last_used_at
		FROM api_keys ak
		ORDER BY ak.created_at DESC
	`

	rows, err := db.Pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []*APIKey
	for rows.Next() {
		var key APIKey
		var orgID string
		err := rows.Scan(
			&key.ID,
			&key.TenantID,
			&orgID,
			&key.Key,
			&key.Name,
			&key.Description,
			&key.Status,
			&key.ExpiresAt,
			&key.CreatedBy,
			&key.CreatedAt,
			&key.LastUsedAt,
		)
		if err != nil {
			return nil, err
		}
		// Ignore NULL or zero UUID
		if orgID != "" && orgID != "00000000-0000-0000-0000-000000000000" {
			key.OrganizationID = &orgID
		}
		keys = append(keys, &key)
	}

	return keys, rows.Err()
}

// ListAPIKeysByOrganizations retrieves API keys for specific organizations (for org_admin)
func (db *Database) ListAPIKeysByOrganizations(ctx context.Context, orgIDs []string) ([]*APIKey, error) {
	if len(orgIDs) == 0 {
		return []*APIKey{}, nil
	}

	query := `
		SELECT id, tenant_id, COALESCE(organization_id::text, ''), key, name, description, status, expires_at, created_by, created_at, last_used_at
		FROM api_keys
		WHERE organization_id = ANY($1)
		ORDER BY created_at DESC
	`

	rows, err := db.Pool.Query(ctx, query, orgIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []*APIKey
	for rows.Next() {
		var key APIKey
		var orgID string
		err := rows.Scan(
			&key.ID,
			&key.TenantID,
			&orgID,
			&key.Key,
			&key.Name,
			&key.Description,
			&key.Status,
			&key.ExpiresAt,
			&key.CreatedBy,
			&key.CreatedAt,
			&key.LastUsedAt,
		)
		if err != nil {
			return nil, err
		}
		// Ignore NULL or zero UUID
		if orgID != "" && orgID != "00000000-0000-0000-0000-000000000000" {
			key.OrganizationID = &orgID
		}
		keys = append(keys, &key)
	}

	return keys, rows.Err()
}