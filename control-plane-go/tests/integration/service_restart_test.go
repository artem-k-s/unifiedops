package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ai-devops/control-plane/internal/database"
)

func TestServiceRestartApproval(t *testing.T) {
	if testing.Short() {
		t.Skip("requires PostgreSQL")
	}
	t.Setenv("UNIFIEDOPS_SERVICE_RESTART_REQUESTS", "true")
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	tenant := env.CreateTestTenant(t, "restart tenant")
	foreignTenant := env.CreateTestTenant(t, "restart foreign")
	org := env.CreateTestOrganization(t, tenant, "restart org")
	agent := env.CreateTestAgent(t, tenant, org, "restart agent")
	requester := env.CreateTestUser(t, tenant, "restart-requester", "restart-requester@example.test", "admin")
	approver := env.CreateTestUser(t, tenant, "restart-approver", "restart-approver@example.test", "admin")
	operator := env.CreateTestUser(t, tenant, "restart-operator", "restart-operator@example.test", "operator")
	outsider := env.CreateTestUser(t, foreignTenant, "restart-outsider", "restart-outsider@example.test", "admin")
	for _, user := range []*TestUser{requester, approver, operator, outsider} {
		env.LoginUser(t, user)
	}

	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := env.DB.Pool.Exec(t.Context(), statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	fingerprint := strings.Repeat("a", 64)
	exec("UPDATE agents SET status = 'active', enrollment_public_key_sha256 = $2 WHERE id = $1", agent, fingerprint)
	exec(`INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, report)
		VALUES ($1, $2, $3, NOW(), '{"service_inventory":{"services":[{"name":"fixture.service","type":"systemd"}]}}')`,
		agent, tenant, org)

	post := func(user *TestUser, path, body string, want int) database.ServiceRestartRequest {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, env.Server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_token", Value: user.SessionToken})
		resp, err := env.Server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s: got status %d, want %d", path, resp.StatusCode, want)
		}
		var result database.ServiceRestartRequest
		if want == http.StatusCreated || want == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	create := "/api/v1/agents/" + agent + "/service-restart-requests"
	body := `{"unit":"fixture.service"}`
	post(operator, create, body, http.StatusForbidden)
	post(outsider, create, body, http.StatusNotFound)
	post(requester, create, `{"unit":"--host.service"}`, http.StatusBadRequest)
	post(requester, create, `{"unit":"fixture.service","operation":"stop"}`, http.StatusBadRequest)
	post(requester, create, `{"unit":"unknown.service"}`, http.StatusNotFound)
	request := post(requester, create, body, http.StatusCreated)
	if request.ID == "" || request.AgentID != agent || request.OrganizationID != org ||
		request.RequestedBy != requester.ID || request.Unit != "fixture.service" || request.ApprovedBy != nil {
		t.Fatalf("unexpected request: %+v", request)
	}

	approve := "/api/v1/service-restart-requests/" + request.ID + "/approve"
	post(operator, approve, "", http.StatusForbidden)
	post(outsider, approve, "", http.StatusNotFound)
	post(requester, approve, "", http.StatusNotFound)
	exec("UPDATE agents SET enrollment_public_key_sha256 = $2 WHERE id = $1", agent, strings.Repeat("b", 64))
	post(approver, approve, "", http.StatusNotFound)
	exec("UPDATE agents SET enrollment_public_key_sha256 = $2 WHERE id = $1", agent, fingerprint)
	approved := post(approver, approve, "", http.StatusOK)
	if approved.ApprovedBy == nil || *approved.ApprovedBy != approver.ID ||
		approved.ApprovedAt == nil || approved.ExpiresAt == nil ||
		approved.ExpiresAt.Sub(*approved.ApprovedAt) != 5*time.Minute {
		t.Fatalf("unexpected approval: %+v", approved)
	}
	post(approver, approve, "", http.StatusNotFound)

	var requests, approvals int
	err := env.DB.Pool.QueryRow(t.Context(), `
		SELECT count(*) FILTER (WHERE action = 'request_restart' AND user_id = $3),
		       count(*) FILTER (WHERE action = 'approve_restart' AND user_id = $4)
		FROM audit_log WHERE tenant_id = $1 AND request_id = $2 AND event_type = 'service_control'
	`, tenant, request.ID, requester.ID, approver.ID).Scan(&requests, &approvals)
	if err != nil || requests != 1 || approvals != 1 {
		t.Fatalf("unexpected audit: %d requests, %d approvals, %v", requests, approvals, err)
	}
}
