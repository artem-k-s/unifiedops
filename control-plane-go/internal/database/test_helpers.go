package database

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
)

// setupTestDB creates a test database connection
func setupTestDB(t *testing.T) *Database {
	t.Helper()

	// Use test database connection or skip
	dbURL := getTestDatabaseURL()
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	db, err := NewDatabase(dbURL)
	if err != nil {
		t.Fatalf("Failed to connect to test database: %v", err)
	}

	return db
}

// cleanupTestDB cleans up test data and closes connection
func cleanupTestDB(t *testing.T, db *Database) {
	t.Helper()

	ctx := context.Background()

	// Clean up test data in reverse FK order
	tables := []string{
		"sessions",
		"user_organizations",
		"api_keys",
		"agent_commands",
		"agents",
		"services",
		"users",
		"organizations",
		"tenants",
	}

	for _, table := range tables {
		_, err := db.Pool.Exec(ctx, "DELETE FROM "+table+" WHERE true")
		if err != nil {
			t.Logf("Warning: Failed to clean up table %s: %v", table, err)
		}
	}

	db.Close()
}

// createTestTenant creates a test tenant
func createTestTenant(t *testing.T, db *Database, tenantID uuid.UUID, name string) {
	t.Helper()

	ctx := context.Background()
	slug := "test-tenant-" + tenantID.String()[:8]
	query := `
		INSERT INTO tenants (id, name, slug, status, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW())
		ON CONFLICT (id) DO NOTHING
	`
	_, err := db.Pool.Exec(ctx, query, tenantID, name, slug)
	if err != nil {
		t.Fatalf("Failed to create test tenant: %v", err)
	}
}

// createTestOrganization creates a test organization
func createTestOrganization(t *testing.T, db *Database, orgID, tenantID uuid.UUID, name string) {
	t.Helper()

	ctx := context.Background()
	slug := "test-org-" + orgID.String()[:8]
	query := `
		INSERT INTO organizations (id, tenant_id, name, slug, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'active', NOW(), NOW())
		ON CONFLICT (id) DO NOTHING
	`
	_, err := db.Pool.Exec(ctx, query, orgID, tenantID, name, slug)
	if err != nil {
		t.Fatalf("Failed to create test organization: %v", err)
	}
}

// createTestUser creates a test user
func createTestUser(t *testing.T, db *Database, userID, tenantID uuid.UUID, username, email, role string) {
	t.Helper()

	ctx := context.Background()
	query := `
		INSERT INTO users (id, tenant_id, username, email, password_hash, role, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', NOW(), NOW())
	`
	_, err := db.Pool.Exec(ctx, query, userID, tenantID, username, email, "hashedpassword", role)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}
}

// createUserOrganization adds user to organization with role
func createUserOrganization(t *testing.T, db *Database, userID, orgID uuid.UUID, role string) {
	t.Helper()

	ctx := context.Background()
	query := `
		INSERT INTO user_organizations (user_id, organization_id, role, created_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (user_id, organization_id) DO NOTHING
	`
	_, err := db.Pool.Exec(ctx, query, userID, orgID, role)
	if err != nil {
		t.Fatalf("Failed to create user organization: %v", err)
	}
}

// getTestDatabaseURL returns test database URL
func getTestDatabaseURL() string {
	// Try environment variable first
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}

	// Fallback to local test DB
	// For local testing: postgresql://aidevops:aidevops_pass_123@localhost:5433/aidevops
	return "postgresql://aidevops:aidevops_pass_123@localhost:5433/aidevops"
}
