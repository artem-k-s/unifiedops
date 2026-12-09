package database

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ListOrganizations returns all organizations for a tenant
func (db *Database) ListOrganizations(ctx context.Context, tenantID string) ([]*Organization, error) {
	query := `
		SELECT id, tenant_id, name, slug, description, status, created_at, updated_at
		FROM organizations
		WHERE tenant_id = $1 AND status = 'active'
		ORDER BY name
	`

	rows, err := db.Pool.Query(ctx, query, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var organizations []*Organization
	for rows.Next() {
		var org Organization
		err := rows.Scan(
			&org.ID,
			&org.TenantID,
			&org.Name,
			&org.Slug,
			&org.Description,
			&org.Status,
			&org.CreatedAt,
			&org.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		organizations = append(organizations, &org)
	}

	return organizations, rows.Err()
}

// GetOrganizationByID returns organization by ID
func (db *Database) GetOrganizationByID(ctx context.Context, orgID string) (*Organization, error) {
	query := `
		SELECT id, tenant_id, name, slug, description, status, created_at, updated_at
		FROM organizations
		WHERE id = $1
	`

	var org Organization
	err := db.Pool.QueryRow(ctx, query, orgID).Scan(
		&org.ID,
		&org.TenantID,
		&org.Name,
		&org.Slug,
		&org.Description,
		&org.Status,
		&org.CreatedAt,
		&org.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &org, nil
}

// CreateOrganization creates a new organization
func (db *Database) CreateOrganization(ctx context.Context, org *Organization) error {
	query := `
		INSERT INTO organizations (tenant_id, name, slug, description, status)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, updated_at
	`

	err := db.Pool.QueryRow(ctx, query,
		org.TenantID,
		org.Name,
		org.Slug,
		org.Description,
		org.Status,
	).Scan(&org.ID, &org.CreatedAt, &org.UpdatedAt)

	return err
}

// UpdateOrganization updates an organization within its tenant.
func (db *Database) UpdateOrganization(ctx context.Context, org *Organization) error {
	query := `
		UPDATE organizations
		SET name = $2,
		    slug = $3,
		    description = $4,
		    status = $5,
		    updated_at = NOW()
		WHERE id = $1 AND tenant_id = $6
	`

	result, err := db.Pool.Exec(ctx, query,
		org.ID,
		org.Name,
		org.Slug,
		org.Description,
		org.Status,
		org.TenantID,
	)

	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// DeleteOrganization soft deletes an organization within the given tenant.
func (db *Database) DeleteOrganization(ctx context.Context, tenantID, orgID string) error {
	query := `
		UPDATE organizations
		SET status = 'inactive',
		    updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2
	`

	result, err := db.Pool.Exec(ctx, query, orgID, tenantID)
	if err == nil && result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}
