package database

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// TestListUsersByOrganizations tests org_admin sees only their orgs' users
func TestListUsersByOrganizations(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping database test in short mode")
	}

	db := setupTestDB(t)
	defer cleanupTestDB(t, db)

	ctx := context.Background()

	// Create tenant
	tenantID := uuid.New()
	createTestTenant(t, db, tenantID, "Test Tenant")

	// Create organizations
	org1ID := uuid.New()
	org2ID := uuid.New()
	createTestOrganization(t, db, org1ID, tenantID, "Org 1")
	createTestOrganization(t, db, org2ID, tenantID, "Org 2")

	// Create users
	user1ID := uuid.New()
	user2ID := uuid.New()
	user3ID := uuid.New()
	createTestUser(t, db, user1ID, tenantID, "user1", "user1@example.com", "user")
	createTestUser(t, db, user2ID, tenantID, "user2", "user2@example.com", "user")
	createTestUser(t, db, user3ID, tenantID, "user3", "user3@example.com", "user")

	// Assign users to organizations
	createUserOrganization(t, db, user1ID, org1ID, "org_user")
	createUserOrganization(t, db, user2ID, org1ID, "org_user")
	createUserOrganization(t, db, user3ID, org2ID, "org_user")

	// Test: List users by organizations
	t.Run("FilterByOrganizations", func(t *testing.T) {
		orgIDs := []string{org1ID.String()}
		users, err := db.ListUsersByOrganizations(ctx, orgIDs)
		if err != nil {
			t.Fatalf("ListUsersByOrganizations failed: %v", err)
		}

		// Should see user1 and user2, not user3
		if len(users) != 2 {
			t.Errorf("Expected 2 users, got %d", len(users))
		}

		foundUser1 := false
		foundUser2 := false
		for _, user := range users {
			if user.ID == user1ID.String() {
				foundUser1 = true
			}
			if user.ID == user2ID.String() {
				foundUser2 = true
			}
			if user.ID == user3ID.String() {
				t.Errorf("Found user3 from org2 - should not be visible!")
			}
		}

		if !foundUser1 {
			t.Errorf("user1 not found")
		}
		if !foundUser2 {
			t.Errorf("user2 not found")
		}
	})

	// Test: Multiple organizations
	t.Run("FilterByMultipleOrganizations", func(t *testing.T) {
		orgIDs := []string{org1ID.String(), org2ID.String()}
		users, err := db.ListUsersByOrganizations(ctx, orgIDs)
		if err != nil {
			t.Fatalf("ListUsersByOrganizations failed: %v", err)
		}

		// Should see all 3 users
		if len(users) != 3 {
			t.Errorf("Expected 3 users, got %d", len(users))
		}
	})
}

// TestGetUserOrganizations tests getting user's organizations
func TestGetUserOrganizations(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping database test in short mode")
	}

	db := setupTestDB(t)
	defer cleanupTestDB(t, db)

	ctx := context.Background()

	// Create tenant
	tenantID := uuid.New()
	createTestTenant(t, db, tenantID, "Test Tenant")

	// Create organizations
	org1ID := uuid.New()
	org2ID := uuid.New()
	createTestOrganization(t, db, org1ID, tenantID, "Org 1")
	createTestOrganization(t, db, org2ID, tenantID, "Org 2")

	// Create user
	userID := uuid.New()
	createTestUser(t, db, userID, tenantID, "testuser", "test@example.com", "user")

	// Assign user to organizations with different roles
	createUserOrganization(t, db, userID, org1ID, "org_admin")
	createUserOrganization(t, db, userID, org2ID, "org_user")

	// Test: Get user organizations
	t.Run("GetUserOrganizations", func(t *testing.T) {
		orgs, err := db.GetUserOrganizations(ctx, tenantID.String(), userID.String())
		if err != nil {
			t.Fatalf("GetUserOrganizations failed: %v", err)
		}

		if len(orgs) != 2 {
			t.Errorf("Expected 2 organizations, got %d", len(orgs))
		}

		// Check roles
		for _, org := range orgs {
			if org.OrganizationID == org1ID.String() && org.Role != "org_admin" {
				t.Errorf("Expected org_admin role for org1, got %s", org.Role)
			}
			if org.OrganizationID == org2ID.String() && org.Role != "org_user" {
				t.Errorf("Expected org_user role for org2, got %s", org.Role)
			}
		}
	})
}
