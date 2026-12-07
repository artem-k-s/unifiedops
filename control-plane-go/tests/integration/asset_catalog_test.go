package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ai-devops/control-plane/internal/database"
)

func TestAssetCatalogScopeAndPagination(t *testing.T) {
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	ctx := t.Context()
	tenant := env.CreateTestTenant(t, "Catalog Tenant")
	externalTenant := env.CreateTestTenant(t, "Other Tenant")
	east := env.CreateTestOrganization(t, tenant, "Catalog East")
	west := env.CreateTestOrganization(t, tenant, "Catalog West")
	externalOrg := env.CreateTestOrganization(t, externalTenant, "External Organization")
	eastAgent := env.CreateTestAgent(t, tenant, east, "east-workstation")
	westAgent := env.CreateTestAgent(t, tenant, west, "west-workstation")
	externalAgent := env.CreateTestAgent(t, externalTenant, externalOrg, "external-workstation")
	movedAgent := env.CreateTestAgent(t, tenant, east, "transferred-workstation")
	viewer := env.CreateTestUser(t, tenant, "catalog-viewer", "catalog-viewer@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, east, "org_viewer")
	env.AddUserToOrganization(t, viewer.ID, west, "org_viewer")
	admin := env.CreateTestUser(t, tenant, "catalog-admin", "catalog-admin@example.test", "admin")
	for _, user := range []*TestUser{viewer, admin} {
		env.LoginUser(t, user)
	}
	if _, err := env.DB.Pool.Exec(ctx, "UPDATE user_organizations SET status = 'inactive' WHERE user_id = $1 AND organization_id = $2", viewer.ID, west); err != nil {
		t.Fatal(err)
	}

	observed := time.Now().UTC().Truncate(time.Microsecond)
	insert := func(tenantID, orgID, agentID, report string) {
		t.Helper()
		if _, err := env.DB.Pool.Exec(ctx, `
			INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, received_at, report)
			VALUES ($1, $2, $3, $4, $4, $5)
		`, agentID, tenantID, orgID, observed, report); err != nil {
			t.Fatal(err)
		}
	}
	insert(tenant, east, eastAgent, `{"network_inventory":{"interfaces":[{"name":"pci_%1"},{"name":"WAN0"}]}}`)
	insert(tenant, west, westAgent, `{"network_inventory":{"interfaces":[{"name":"west-nic"}]}}`)
	insert(externalTenant, externalOrg, externalAgent, `{"network_inventory":{"interfaces":[{"name":"external-nic"}]}}`)
	insert(tenant, east, movedAgent, `{"network_inventory":{"interfaces":[{"name":"previous-org-nic"}]}}`)
	if _, err := env.DB.Pool.Exec(ctx, "UPDATE agents SET organization_id = $1 WHERE id = $2", west, movedAgent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Pool.Exec(ctx, `
		INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, received_at, report)
		VALUES ($1, $2, $3, $4, $4, '{"network_inventory":{"interfaces":[{"name":"was-retired"}]}}')
		ON CONFLICT (agent_id) DO UPDATE SET report = EXCLUDED.report, collected_at = EXCLUDED.collected_at, received_at = EXCLUDED.received_at
	`, eastAgent, tenant, east, observed.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Pool.Exec(ctx, `
		UPDATE agent_inventory SET report = '{"network_inventory":{"interfaces":[{"name":"pci_%1"},{"name":"WAN0"}]}}',
			collected_at = $2, received_at = $2 WHERE agent_id = $1
	`, eastAgent, observed); err != nil {
		t.Fatal(err)
	}

	type response struct {
		Assets []database.AssetCatalogItem `json:"assets"`
		Cursor string                      `json:"next_cursor"`
	}
	read := func(user *TestUser, query string, status int) response {
		t.Helper()
		res := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/assets"+query, user)
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("GET assets %q: status = %d, want %d", query, res.StatusCode, status)
		}
		var payload response
		if status == http.StatusOK {
			if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload.Assets == nil {
				t.Fatal("expected an array for assets")
			}
		}
		return payload
	}
	read(&TestUser{}, "", http.StatusSeeOther)
	for _, query := range []string{
		"?limit=0", "?limit=101", "?kind=unrecognized", "?cursor=abc", "?organization_id=bad",
		"?agent_id=bad", "?observation=unknown", "?q=%00", "?q=" + strings.Repeat("x", 201),
	} {
		read(viewer, query, http.StatusBadRequest)
	}
	for _, query := range []string{"?organization_id=" + west, "?agent_id=" + westAgent, "?organization_id=" + externalOrg} {
		read(viewer, query, http.StatusNotFound)
	}
	read(admin, "?organization_id="+externalOrg, http.StatusNotFound)

	assets := read(admin, "", http.StatusOK).Assets
	if len(assets) != 5 {
		t.Fatalf("admin saw retired, transferred, or external data: %+v", assets)
	}
	assets = read(viewer, "?q=EAST-WORKSTATION", http.StatusOK).Assets
	if len(assets) != 3 {
		t.Fatalf("viewer scope or hostname search: %+v", assets)
	}
	for _, asset := range assets {
		if asset.OrganizationID != east || asset.AgentID != eastAgent || !asset.ObservedAt.Equal(observed) {
			t.Fatalf("invalid catalog provenance: %+v", asset)
		}
	}
	literal := read(viewer, "?kind=network_interface&q="+url.QueryEscape("_%"), http.StatusOK).Assets
	if len(literal) != 1 || literal[0].Name != "pci_%1" {
		t.Fatalf("literal search treated percent or underscore as a wildcard: %+v", literal)
	}
	if empty := read(viewer, "?q=was-retired", http.StatusOK); len(empty.Assets) != 0 || empty.Cursor != "" {
		t.Fatalf("retired inventory was visible: %+v", empty)
	}

	query := "?organization_id=" + east + "&kind=network_interface&limit=1"
	first := read(viewer, query, http.StatusOK)
	if len(first.Assets) != 1 || first.Cursor == "" {
		t.Fatalf("expected the first filtered page and a continuation: %+v", first)
	}
	second := read(viewer, query+"&cursor="+url.QueryEscape(first.Cursor), http.StatusOK)
	if len(second.Assets) != 1 || second.Cursor != "" || second.Assets[0].ID >= first.Assets[0].ID {
		t.Fatalf("equal observation times did not paginate by ID: first=%+v second=%+v", first, second)
	}
	names := []string{first.Assets[0].Name, second.Assets[0].Name}
	slices.Sort(names)
	if !slices.Equal(names, []string{"WAN0", "pci_%1"}) {
		t.Fatalf("unexpected page contents: %v", names)
	}

	if _, err := env.DB.Pool.Exec(ctx, `
		UPDATE agent_inventory SET report = '{"hardware":{"cpu_count":4}}',
			collected_at = $2, received_at = $2 WHERE agent_id = $1
	`, eastAgent, observed.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	earlier := read(viewer, "?observation=earlier", http.StatusOK)
	if len(earlier.Assets) != 2 || earlier.Assets[0].ObservedInLatestSnapshot || earlier.Assets[1].ObservedInLatestSnapshot {
		t.Fatalf("unexpected earlier observations: %+v", earlier)
	}
	latest := read(viewer, "?observation=latest", http.StatusOK)
	if len(latest.Assets) != 1 || latest.Assets[0].Kind != "host" || !latest.Assets[0].ObservedInLatestSnapshot {
		t.Fatalf("unexpected latest observations: %+v", latest)
	}
}
