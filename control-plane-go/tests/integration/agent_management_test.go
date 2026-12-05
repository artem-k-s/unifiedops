package integration

import (
	"net/http"
	"testing"
)

func TestAgentManagementAndHistoryScope(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping PostgreSQL integration test in short mode")
	}
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	tenant := env.CreateTestTenant(t, "Agent Tenant")
	externalTenant := env.CreateTestTenant(t, "Other Tenant")
	org := env.CreateTestOrganization(t, tenant, "Agent Org")
	otherOrg := env.CreateTestOrganization(t, tenant, "Other Org")
	externalOrg := env.CreateTestOrganization(t, externalTenant, "External Org")
	agent := env.CreateTestAgent(t, tenant, org, "visible-agent")
	otherAgent := env.CreateTestAgent(t, tenant, otherOrg, "other-org-agent")
	externalAgent := env.CreateTestAgent(t, externalTenant, externalOrg, "other-tenant-agent")

	operator := env.CreateTestUser(t, tenant, "agent-operator", "operator@example.test", "operator")
	env.AddUserToOrganization(t, operator.ID, org, "org_user")
	env.LoginUser(t, operator)
	admin := env.CreateTestUser(t, tenant, "agent-admin", "admin@example.test", "admin")
	env.LoginUser(t, admin)

	request := func(user *TestUser, method, path string, want int) {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, method, path, user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, want)
	}
	for _, item := range []struct {
		id      string
		visible bool
	}{
		{agent, true}, {otherAgent, false}, {externalAgent, false},
	} {
		var commandID string
		err := env.DB.Pool.QueryRow(t.Context(), `
			INSERT INTO agent_commands (agent_id, command, status) VALUES ($1, 'historical test record', 'completed')
			RETURNING id
		`, item.id).Scan(&commandID)
		if err != nil {
			t.Fatal(err)
		}
		want := http.StatusNotFound
		if item.visible {
			want = http.StatusOK
		}
		request(operator, http.MethodGet, "/api/v1/commands/"+commandID, want)
		request(operator, http.MethodPost, "/api/v1/agents/"+item.id+"/approve", want)
	}

	request(admin, http.MethodDelete, "/api/v1/agents/"+externalAgent, http.StatusNotFound)
	request(operator, http.MethodDelete, "/api/v1/agents/"+agent, http.StatusForbidden)
	request(admin, http.MethodDelete, "/api/v1/agents/"+agent, http.StatusOK)
	var approvals, deletions int
	err := env.DB.Pool.QueryRow(t.Context(), `
		SELECT
			count(*) FILTER (WHERE event_type = 'agent_approve' AND actor = $2),
			count(*) FILTER (WHERE event_type = 'agent_delete' AND actor = $3)
		FROM audit_log WHERE tenant_id = $1 AND resource_id = $4
	`, tenant, operator.Username, admin.Username, agent).Scan(&approvals, &deletions)
	if err != nil || approvals != 1 || deletions != 1 {
		t.Fatalf("unexpected management audit entries: approve=%d delete=%d (%v)", approvals, deletions, err)
	}

	for _, retired := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/agents/" + otherAgent + "/execute"},
		{http.MethodGet, "/api/v1/agents/" + otherAgent + "/commands/pending"},
		{http.MethodPost, "/api/v1/agents/" + otherAgent + "/services/sync"},
		{http.MethodPost, "/api/v1/commands/" + otherAgent + "/result"},
		{http.MethodPost, "/api/v1/services/" + otherAgent + "/restart"},
	} {
		request(admin, retired.method, retired.path, http.StatusGone)
	}
}
