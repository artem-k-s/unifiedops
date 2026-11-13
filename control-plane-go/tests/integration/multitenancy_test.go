package integration

import (
	"io"
	"testing"
)

// TestMultiTenancy_UsersIsolation tests that users from different tenants are isolated
func TestMultiTenancy_UsersIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// Setup: Create two tenants
	tenant1ID := env.CreateTestTenant(t, "Tenant 1")
	tenant2ID := env.CreateTestTenant(t, "Tenant 2")

	// Create organizations for each tenant
	org1ID := env.CreateTestOrganization(t, tenant1ID, "Org 1")
	org2ID := env.CreateTestOrganization(t, tenant2ID, "Org 2")

	// Create admin users for each tenant
	admin1 := env.CreateTestUser(t, tenant1ID, "admin1", "admin1@test.com", "admin")
	env.AddUserToOrganization(t, admin1.ID, org1ID, "org_admin")

	admin2 := env.CreateTestUser(t, tenant2ID, "admin2", "admin2@test.com", "admin")
	env.AddUserToOrganization(t, admin2.ID, org2ID, "org_admin")

	// Create regular users
	user1 := env.CreateTestUser(t, tenant1ID, "user1", "user1@test.com", "user")
	env.AddUserToOrganization(t, user1.ID, org1ID, "org_user")

	user2 := env.CreateTestUser(t, tenant2ID, "user2", "user2@test.com", "user")
	env.AddUserToOrganization(t, user2.ID, org2ID, "org_user")

	// Test: Login as admin1 (tenant1)
	env.LoginUser(t, admin1)

	resp := env.MakeAuthenticatedRequest(t, "GET", "/api/users", admin1)
	defer resp.Body.Close()

	AssertHTTPStatus(t, resp, 200)

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Should see users from tenant1
	AssertContains(t, bodyStr, "admin1")
	AssertContains(t, bodyStr, "user1")

	// Should NOT see users from tenant2
	AssertNotContains(t, bodyStr, "admin2")
	AssertNotContains(t, bodyStr, "user2")
}

// TestMultiTenancy_OrganizationsIsolation tests organization isolation
func TestMultiTenancy_OrganizationsIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// Setup: Create two tenants
	tenant1ID := env.CreateTestTenant(t, "Tenant 1")
	tenant2ID := env.CreateTestTenant(t, "Tenant 2")

	// Create organizations
	org1ID := env.CreateTestOrganization(t, tenant1ID, "Tenant1 Org")
	_ = env.CreateTestOrganization(t, tenant2ID, "Tenant2 Org")

	// Create admin users
	admin1 := env.CreateTestUser(t, tenant1ID, "admin1", "admin1@test.com", "admin")
	env.AddUserToOrganization(t, admin1.ID, org1ID, "org_admin")

	// Login as admin1
	env.LoginUser(t, admin1)

	// Test: Get organizations list
	resp := env.MakeAuthenticatedRequest(t, "GET", "/api/organizations", admin1)
	defer resp.Body.Close()

	AssertHTTPStatus(t, resp, 200)

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Should see org from tenant1
	AssertContains(t, bodyStr, "Tenant1 Org")

	// Should NOT see org from tenant2
	AssertNotContains(t, bodyStr, "Tenant2 Org")
}

// TestMultiTenancy_AgentsIsolation tests agent isolation by tenant
func TestMultiTenancy_AgentsIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// Setup: Create two tenants
	tenant1ID := env.CreateTestTenant(t, "Tenant 1")
	tenant2ID := env.CreateTestTenant(t, "Tenant 2")

	// Create organizations
	org1ID := env.CreateTestOrganization(t, tenant1ID, "Org 1")
	org2ID := env.CreateTestOrganization(t, tenant2ID, "Org 2")

	// Create agents (simulated in DB)
	env.CreateTestAgent(t, tenant1ID, org1ID, "agent1.tenant1.com")
	env.CreateTestAgent(t, tenant2ID, org2ID, "agent2.tenant2.com")

	// Create admin users
	admin1 := env.CreateTestUser(t, tenant1ID, "admin1", "admin1@test.com", "admin")
	env.AddUserToOrganization(t, admin1.ID, org1ID, "org_admin")

	// Login as admin1
	env.LoginUser(t, admin1)

	// Test: Get agents list
	resp := env.MakeAuthenticatedRequest(t, "GET", "/api/agents", admin1)
	defer resp.Body.Close()

	AssertHTTPStatus(t, resp, 200)

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Should see agent from tenant1
	AssertContains(t, bodyStr, "agent1.tenant1.com")

	// Should NOT see agent from tenant2
	AssertNotContains(t, bodyStr, "agent2.tenant2.com")
}

// TestMultiTenancy_CrossTenantDataLeak tests no data leakage between tenants
func TestMultiTenancy_CrossTenantDataLeak(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// Setup: Create two tenants with similar data
	tenant1ID := env.CreateTestTenant(t, "Company A")
	tenant2ID := env.CreateTestTenant(t, "Company B")

	// Both tenants have organization with same name
	org1ID := env.CreateTestOrganization(t, tenant1ID, "Production")
	org2ID := env.CreateTestOrganization(t, tenant2ID, "Production")

	// Both tenants have user with same username (in different tenants)
	user1 := env.CreateTestUser(t, tenant1ID, "john.doe", "john@companya.com", "user")
	env.AddUserToOrganization(t, user1.ID, org1ID, "org_user")

	user2 := env.CreateTestUser(t, tenant2ID, "john.doe", "john@companyb.com", "user")
	env.AddUserToOrganization(t, user2.ID, org2ID, "org_user")

	// Create admins
	admin1 := env.CreateTestUser(t, tenant1ID, "admin1", "admin@companya.com", "admin")
	env.AddUserToOrganization(t, admin1.ID, org1ID, "org_admin")

	// Login as admin1 (Company A)
	env.LoginUser(t, admin1)

	// Test: Get users
	resp := env.MakeAuthenticatedRequest(t, "GET", "/api/users", admin1)
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Should see john@companya.com
	AssertContains(t, bodyStr, "john@companya.com")

	// Should NOT see john@companyb.com (different tenant)
	AssertNotContains(t, bodyStr, "john@companyb.com")
}
