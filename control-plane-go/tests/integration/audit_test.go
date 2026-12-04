package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ai-devops/control-plane/internal/database"
)

func TestAgentAuditLog(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping PostgreSQL integration test in short mode")
	}

	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	tenant := env.CreateTestTenant(t, "Audit Tenant")
	otherTenant := env.CreateTestTenant(t, "Other Tenant")
	org := env.CreateTestOrganization(t, tenant, "Audit Organization")
	otherOrg := env.CreateTestOrganization(t, tenant, "Other Organization")
	externalOrg := env.CreateTestOrganization(t, otherTenant, "External Organization")
	agent := env.CreateTestAgent(t, tenant, org, "audit-agent")
	otherAgent := env.CreateTestAgent(t, tenant, otherOrg, "other-org-agent")
	externalAgent := env.CreateTestAgent(t, otherTenant, externalOrg, "other-tenant-agent")

	viewer := env.CreateTestUser(t, tenant, "audit-viewer", "audit-viewer@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, org, "org_viewer")
	env.LoginUser(t, viewer)

	ctx := context.Background()
	if err := env.DB.LogAgentActivity(ctx, agent, "registered", "Agent registered", nil); err != nil {
		t.Fatal(err)
	}
	address := "192.0.2.10"
	entry := database.AuditLog{
		EventType: "service_control",
		Actor:     "audit-test",
		AgentID:   &agent,
		IPAddress: &address,
		Action:    "restart",
		Status:    "success",
		Metadata:  map[string]interface{}{"source": "test"},
	}
	if err := env.DB.CreateActivityLog(ctx, &entry); err != nil {
		t.Fatal(err)
	}

	// Historical events can have an agent reference and a conflicting tenant.
	_, err := env.DB.Pool.Exec(ctx, `
		INSERT INTO audit_log (event_type, actor, agent_id, tenant_id)
		VALUES ('system_event', 'other-tenant', $1, $2)
	`, agent, otherTenant)
	if err != nil {
		t.Fatal(err)
	}

	resp := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/agents/"+agent+"/activity?limit=1", viewer)
	defer resp.Body.Close()
	AssertHTTPStatus(t, resp, http.StatusOK)
	var events []database.AuditLog
	if err := json.NewDecoder(resp.Body).Decode(&events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d audit events, want 1", len(events))
	}
	event := events[0]
	if event.ID != entry.ID || event.EventType != entry.EventType || event.Action != entry.Action ||
		event.TenantID == nil || *event.TenantID != tenant || event.AgentID == nil || *event.AgentID != agent ||
		event.IPAddress == nil || event.Metadata["source"] != "test" || event.Timestamp.IsZero() {
		t.Fatalf("unexpected audit event: %+v", event)
	}

	for _, id := range []string{otherAgent, externalAgent} {
		resp := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/agents/"+id+"/activity", viewer)
		resp.Body.Close()
		AssertHTTPStatus(t, resp, http.StatusNotFound)
	}
}
