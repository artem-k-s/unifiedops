package integration

import (
	"io"
	"net/http"
	"sync/atomic"
	"testing"
)

// TestRBAC_OrgAdminCanOnlySeeOwnOrganizations tests that org_admin sees only their orgs
func TestRBAC_OrgAdminCanOnlySeeOwnOrganizations(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// Setup: Create tenant
	tenantID := env.CreateTestTenant(t, "Test Tenant")

	// Create organizations
	org1ID := env.CreateTestOrganization(t, tenantID, "Organization 1")
	org2ID := env.CreateTestOrganization(t, tenantID, "Organization 2")
	org3ID := env.CreateTestOrganization(t, tenantID, "Organization 3")

	// Create org_admin user with access to org1 and org2
	orgAdmin := env.CreateTestUser(t, tenantID, "orgadmin1", "orgadmin1@test.com", "user")
	env.AddUserToOrganization(t, orgAdmin.ID, org1ID, "org_admin")
	env.AddUserToOrganization(t, orgAdmin.ID, org2ID, "org_admin")

	// Create another user in org3
	user3 := env.CreateTestUser(t, tenantID, "user3", "user3@test.com", "user")
	env.AddUserToOrganization(t, user3.ID, org3ID, "org_user")

	// Login as org_admin
	env.LoginUser(t, orgAdmin)

	// Test: Request user list (should see only users from org1 and org2)
	resp := env.MakeAuthenticatedRequest(t, "GET", "/api/v1/users", orgAdmin)
	defer resp.Body.Close()

	AssertHTTPStatus(t, resp, 200)

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Should see orgadmin1 (in org1, org2)
	AssertContains(t, bodyStr, "orgadmin1")

	// Should NOT see user3 (in org3)
	AssertNotContains(t, bodyStr, "user3")
}

// TestRBAC_GlobalAdminSeesAllOrganizations tests that admin sees everything
func TestRBAC_GlobalAdminSeesAllOrganizations(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// Setup: Create tenant
	tenantID := env.CreateTestTenant(t, "Test Tenant")

	// Create organizations
	org1ID := env.CreateTestOrganization(t, tenantID, "Organization 1")
	org2ID := env.CreateTestOrganization(t, tenantID, "Organization 2")

	// Create global admin
	admin := env.CreateTestUser(t, tenantID, "admin", "admin@test.com", "admin")

	// Create users in different organizations
	user1 := env.CreateTestUser(t, tenantID, "user1", "user1@test.com", "user")
	env.AddUserToOrganization(t, user1.ID, org1ID, "org_user")

	user2 := env.CreateTestUser(t, tenantID, "user2", "user2@test.com", "user")
	env.AddUserToOrganization(t, user2.ID, org2ID, "org_user")

	// Login as admin
	env.LoginUser(t, admin)

	// Test: Request user list (should see all users)
	resp := env.MakeAuthenticatedRequest(t, "GET", "/api/v1/users", admin)
	defer resp.Body.Close()

	AssertHTTPStatus(t, resp, 200)

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Should see all users
	AssertContains(t, bodyStr, "admin")
	AssertContains(t, bodyStr, "user1")
	AssertContains(t, bodyStr, "user2")
}

// TestRBAC_OrgAdminCannotAccessOtherOrgs tests access control
func TestRBAC_OrgAdminCannotAccessOtherOrgs(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// Setup: Create tenant
	tenantID := env.CreateTestTenant(t, "Test Tenant")

	// Create organizations
	org1ID := env.CreateTestOrganization(t, tenantID, "Organization 1")
	org2ID := env.CreateTestOrganization(t, tenantID, "Organization 2")

	// Create org_admin for org1
	orgAdmin1 := env.CreateTestUser(t, tenantID, "orgadmin1", "orgadmin1@test.com", "user")
	env.AddUserToOrganization(t, orgAdmin1.ID, org1ID, "org_admin")

	// Create org_admin for org2
	orgAdmin2 := env.CreateTestUser(t, tenantID, "orgadmin2", "orgadmin2@test.com", "user")
	env.AddUserToOrganization(t, orgAdmin2.ID, org2ID, "org_admin")

	// Login as orgAdmin1
	env.LoginUser(t, orgAdmin1)

	// Test: orgAdmin1 should see only users from org1
	resp := env.MakeAuthenticatedRequest(t, "GET", "/api/v1/users", orgAdmin1)
	defer resp.Body.Close()

	AssertHTTPStatus(t, resp, 200)

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Should see orgadmin1
	AssertContains(t, bodyStr, "orgadmin1")

	// Should NOT see orgadmin2 (different org)
	AssertNotContains(t, bodyStr, "orgadmin2")
}

// TestRBAC_OrgUserCannotManageUsers tests that org_user cannot manage users
func TestRBAC_OrgUserCannotManageUsers(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// Setup: Create tenant
	tenantID := env.CreateTestTenant(t, "Test Tenant")

	// Create organization
	orgID := env.CreateTestOrganization(t, tenantID, "Organization 1")

	// Create org_user
	orgUser := env.CreateTestUser(t, tenantID, "orguser1", "orguser1@test.com", "user")
	env.AddUserToOrganization(t, orgUser.ID, orgID, "org_user")

	// Login as org_user
	env.LoginUser(t, orgUser)

	// Test: Try to access user management page (should be forbidden or redirected)
	resp := env.MakeAuthenticatedRequest(t, "GET", "/settings/users", orgUser)
	defer resp.Body.Close()

	// org_user should not have access to user management
	// Depending on implementation, this could be 403 Forbidden or redirect
	if resp.StatusCode != 403 && resp.StatusCode != 302 {
		t.Errorf("Expected status 403 or 302, got %d", resp.StatusCode)
	}
}

type proxyTestTransport struct {
	local     http.RoundTripper
	forwarded atomic.Int32
}

func (p *proxyTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Hostname() == "127.0.0.1" || req.URL.Hostname() == "::1" {
		return p.local.RoundTrip(req)
	}
	p.forwarded.Add(1)
	return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{"X-Test-Upstream": {req.URL.Host}}, Body: http.NoBody}, nil
}

func TestInfrastructureProxyAuthorization(t *testing.T) {
	if testing.Short() {
		t.Skip("requires PostgreSQL")
	}
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	tenant := env.CreateTestTenant(t, "Proxy")
	org := env.CreateTestOrganization(t, tenant, "Proxy org")
	user := env.CreateTestUser(t, tenant, "proxy-user", "proxy@example.test", "user")
	env.AddUserToOrganization(t, user.ID, org, "org_admin")
	env.LoginUser(t, user)
	admin := env.CreateTestUser(t, tenant, "proxy-admin", "proxy-admin@example.test", "admin")
	env.LoginUser(t, admin)
	// Keep the real middleware and reverse proxies, without contacting infrastructure.
	// This test must stay serial while the process-wide transport is replaced.
	transport := &proxyTestTransport{local: http.DefaultTransport}
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = transport.local }()
	for path, host := range map[string]string{"/grafana/": "grafana:3000", "/jaeger/": "jaeger:16686", "/prometheus/": "prometheus:9090", "/portainer/": "portainer:9000"} {
		t.Run(path, func(t *testing.T) {
			before := transport.forwarded.Load()
			resp := env.MakeAuthenticatedRequest(t, "GET", path, &TestUser{})
			resp.Body.Close()
			AssertHTTPStatus(t, resp, 303)
			for _, method := range []string{"GET", "POST"} {
				resp := env.MakeAuthenticatedRequest(t, method, path, user)
				resp.Body.Close()
				AssertHTTPStatus(t, resp, 403)
			}
			if transport.forwarded.Load() != before {
				t.Fatal("denied request reached upstream")
			}
			resp = env.MakeAuthenticatedRequest(t, "GET", path, admin)
			resp.Body.Close()
			AssertHTTPStatus(t, resp, http.StatusNoContent)
			if transport.forwarded.Load() != before+1 || resp.Header.Get("X-Test-Upstream") != host {
				t.Fatal("unexpected proxy destination or request count")
			}
		})
	}
}
