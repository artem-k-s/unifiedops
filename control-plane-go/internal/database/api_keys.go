package database

import (
	"context"
	"crypto/sha256"
)

const organizationKeyScope = `
	o.tenant_id = $1 AND ($2::uuid IS NULL OR EXISTS (
		SELECT 1 FROM user_organizations uo
		WHERE uo.user_id = $2 AND uo.organization_id = o.id
		  AND uo.role = 'org_admin' AND uo.status = 'active'
	))
`

func (db *Database) CreateAPIKey(ctx context.Context, key *APIKey, viewerID *string) error {
	query := `
		INSERT INTO api_keys (tenant_id, organization_id, key_hash, name, description, status, expires_at, created_by)
		SELECT o.tenant_id, o.id, $4, $5, $6, $7, COALESCE($8::timestamptz, now() + interval '90 days'), $9
		FROM organizations o WHERE o.id = $3 AND ` + organizationKeyScope + `
		RETURNING id, created_at, expires_at
	`
	digest := sha256.Sum256([]byte(key.Key))
	return db.Pool.QueryRow(ctx, query, key.TenantID, viewerID, key.OrganizationID, digest[:],
		key.Name, key.Description, key.Status, key.ExpiresAt, key.CreatedBy).Scan(&key.ID, &key.CreatedAt, &key.ExpiresAt)
}

func (db *Database) RevokeAPIKey(ctx context.Context, keyID, tenantID string) error {
	query := `UPDATE api_keys SET status = 'revoked' WHERE id = $1 AND tenant_id = $2 RETURNING id`
	var revokedID string
	return db.Pool.QueryRow(ctx, query, keyID, tenantID).Scan(&revokedID)
}

func (db *Database) ListAPIKeys(ctx context.Context, tenantID string, viewerID *string) ([]*APIKey, error) {
	query := `
		SELECT ak.id, ak.tenant_id, ak.organization_id, ak.name, COALESCE(ak.description, ''),
		       ak.status, ak.expires_at, COALESCE(ak.created_by::text, ''), ak.created_at, ak.last_used_at
		FROM api_keys ak
		WHERE ak.tenant_id = $1 AND ($2::uuid IS NULL OR EXISTS (
			SELECT 1 FROM organizations o WHERE o.id = ak.organization_id AND ` + organizationKeyScope + `
		))
		ORDER BY ak.created_at DESC, ak.id
	`
	rows, err := db.Pool.Query(ctx, query, tenantID, viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	keys := make([]*APIKey, 0)
	for rows.Next() {
		var key APIKey
		if err := rows.Scan(&key.ID, &key.TenantID, &key.OrganizationID, &key.Name, &key.Description,
			&key.Status, &key.ExpiresAt, &key.CreatedBy, &key.CreatedAt, &key.LastUsedAt); err != nil {
			return nil, err
		}
		keys = append(keys, &key)
	}
	return keys, rows.Err()
}
