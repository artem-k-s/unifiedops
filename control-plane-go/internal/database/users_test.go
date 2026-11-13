package database

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// TestGetUserByUsername tests user retrieval by username
func TestGetUserByUsername(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping database test in short mode")
	}

	db := setupTestDB(t)
	defer cleanupTestDB(t, db)

	ctx := context.Background()

	// Create test tenant
	tenantID := uuid.New()
	createTestTenant(t, db, tenantID, "Test Tenant")

	// Create test user
	userID := uuid.New()
	username := "testuser"
	email := "test@example.com"
	createTestUser(t, db, userID, tenantID, username, email, "user")

	// Test: Get existing user
	t.Run("GetExistingUser", func(t *testing.T) {
		user, err := db.GetUserByUsername(ctx, username)
		if err != nil {
			t.Fatalf("Expected no error, got: %v", err)
		}
		if user.Username != username {
			t.Errorf("Expected username %s, got %s", username, user.Username)
		}
		if user.Email != email {
			t.Errorf("Expected email %s, got %s", email, user.Email)
		}
		if user.Role != "user" {
			t.Errorf("Expected role 'user', got %s", user.Role)
		}
		if user.TenantID != tenantID.String() {
			t.Errorf("Expected tenant_id %s, got %s", tenantID.String(), user.TenantID)
		}
	})

	// Test: Get non-existing user
	t.Run("GetNonExistingUser", func(t *testing.T) {
		user, err := db.GetUserByUsername(ctx, "nonexistent")
		if err == nil {
			t.Fatalf("Expected error, got nil")
		}
		if err != ErrUserNotFound {
			t.Errorf("Expected ErrUserNotFound, got: %v", err)
		}
		if user != nil {
			t.Errorf("Expected nil user, got: %v", user)
		}
	})
}

// TestGetUserByEmail tests email uniqueness check
func TestGetUserByEmail(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping database test in short mode")
	}

	db := setupTestDB(t)
	defer cleanupTestDB(t, db)

	ctx := context.Background()

	// Create test tenant
	tenantID := uuid.New()
	createTestTenant(t, db, tenantID, "Test Tenant")

	// Create test user
	userID := uuid.New()
	email := "unique@example.com"
	createTestUser(t, db, userID, tenantID, "testuser", email, "user")

	// Test: Email exists
	t.Run("EmailExists", func(t *testing.T) {
		user, err := db.GetUserByEmail(ctx, email)
		if err != nil {
			t.Fatalf("Expected no error, got: %v", err)
		}
		if user.Email != email {
			t.Errorf("Expected email %s, got %s", email, user.Email)
		}
	})

	// Test: Email does not exist
	t.Run("EmailDoesNotExist", func(t *testing.T) {
		user, err := db.GetUserByEmail(ctx, "nonexistent@example.com")
		if err == nil {
			t.Fatalf("Expected error, got nil")
		}
		if err != ErrUserNotFound {
			t.Errorf("Expected ErrUserNotFound, got: %v", err)
		}
		if user != nil {
			t.Errorf("Expected nil user, got: %v", user)
		}
	})
}

// TestMultiTenancyIsolation tests that users are isolated by tenant_id
func TestMultiTenancyIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping database test in short mode")
	}

	db := setupTestDB(t)
	defer cleanupTestDB(t, db)

	ctx := context.Background()

	// Create two tenants
	tenant1ID := uuid.New()
	tenant2ID := uuid.New()
	createTestTenant(t, db, tenant1ID, "Tenant 1")
	createTestTenant(t, db, tenant2ID, "Tenant 2")

	// Create users in different tenants
	user1ID := uuid.New()
	createTestUser(t, db, user1ID, tenant1ID, "user1", "user1@example.com", "user")

	user2ID := uuid.New()
	createTestUser(t, db, user2ID, tenant2ID, "user2", "user2@example.com", "user")

	// Test: List users by tenant
	t.Run("ListUsersByTenant", func(t *testing.T) {
		// Get users for tenant 1
		query := `SELECT id FROM users WHERE tenant_id = $1`
		rows, err := db.Pool.Query(ctx, query, tenant1ID)
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		defer rows.Close()

		var userIDs []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatalf("Scan failed: %v", err)
			}
			userIDs = append(userIDs, id)
		}

		// Should only see user1
		if len(userIDs) != 1 {
			t.Errorf("Expected 1 user, got %d", len(userIDs))
		}

		found := false
		for _, id := range userIDs {
			if id == user1ID.String() {
				found = true
			}
			if id == user2ID.String() {
				t.Errorf("Found user2 in tenant1 - multi-tenancy breach!")
			}
		}
		if !found {
			t.Errorf("user1 not found in tenant1")
		}
	})
}
