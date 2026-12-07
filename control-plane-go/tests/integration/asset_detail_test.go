package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/ai-devops/control-plane/internal/database"
)

func TestAssetDetailScopeFreshnessAndRelationships(t *testing.T) {
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	ctx := t.Context()
	tenant := env.CreateTestTenant(t, "Asset Detail Tenant")
	otherTenant := env.CreateTestTenant(t, "External Detail Tenant")
	organization := env.CreateTestOrganization(t, tenant, "Asset Owners")
	otherOrganization := env.CreateTestOrganization(t, tenant, "Other Organization")
	agent := env.CreateTestAgent(t, tenant, organization, "asset-detail-agent")

	owner := env.CreateTestUser(t, tenant, "detail-owner", "detail-owner@example.test", "viewer")
	env.AddUserToOrganization(t, owner.ID, organization, "org_viewer")
	viewer := env.CreateTestUser(t, tenant, "detail-viewer", "detail-viewer@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, otherOrganization, "org_viewer")
	externalAdmin := env.CreateTestUser(t, otherTenant, "detail-external", "detail-external@example.test", "admin")
	for _, user := range []*TestUser{owner, viewer, externalAdmin} {
		env.LoginUser(t, user)
	}

	const interfaceCount = database.AssetRelationshipPageSize + 2
	interfaces := make([]map[string]any, 0, interfaceCount)
	for i := range interfaceCount {
		interfaces = append(interfaces, map[string]any{"name": fmt.Sprintf("iface-%02d", i), "mtu": 1500})
	}
	initial, err := json.Marshal(map[string]any{
		"network_inventory": map[string]any{"interfaces": interfaces},
	})
	if err != nil {
		t.Fatal(err)
	}
	first := time.Now().UTC().Truncate(time.Microsecond)
	latest := first.Add(time.Minute)
	if _, err := env.DB.Pool.Exec(ctx, `
		INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, received_at, report)
		VALUES ($1, $2, $3, $4, $4, $5)
	`, agent, tenant, organization, first, initial); err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Pool.Exec(ctx, `
		UPDATE agent_inventory SET collected_at = $2, received_at = $2, report = '{"hardware":{"cpu_count":4}}'
		WHERE agent_id = $1
	`, agent, latest); err != nil {
		t.Fatal(err)
	}
	var interfaceID, hostID string
	if err := env.DB.Pool.QueryRow(ctx, `
		SELECT id FROM inventory_assets WHERE agent_id = $1 AND kind = 'network_interface' AND name = 'iface-00'
	`, agent).Scan(&interfaceID); err != nil {
		t.Fatal(err)
	}
	if err := env.DB.Pool.QueryRow(ctx, `
		SELECT id FROM inventory_assets WHERE agent_id = $1 AND kind = 'host'
	`, agent).Scan(&hostID); err != nil {
		t.Fatal(err)
	}

	read := func(user *TestUser, suffix string, status int) database.AssetDetail {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/assets/"+suffix, user)
		defer response.Body.Close()
		if response.StatusCode != status {
			t.Fatalf("get %s: got status %d, want %d", suffix, response.StatusCode, status)
		}
		var asset database.AssetDetail
		if status == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&asset); err != nil {
				t.Fatal(err)
			}
			if asset.Relationships == nil {
				t.Fatal("expected a relationship array")
			}
		}
		return asset
	}

	read(&TestUser{}, interfaceID, http.StatusSeeOther)
	read(viewer, interfaceID, http.StatusNotFound)
	read(externalAdmin, hostID, http.StatusNotFound)
	read(owner, "invalid", http.StatusNotFound)
	read(owner, hostID+"?related_page=0", http.StatusBadRequest)
	read(owner, hostID+"?related_page=9223372036854775807", http.StatusBadRequest)

	network := read(owner, interfaceID, http.StatusOK)
	if network.Kind != "network_interface" || network.ObservedInLatestSnapshot || !network.ObservedAt.Equal(first) ||
		!network.LatestSnapshotAt.Equal(latest) || network.OrganizationID != organization || network.RelationshipTotal != 1 {
		t.Fatalf("unexpected network observation: %+v", network)
	}
	if related := network.Relationships; len(related) != 1 || related[0].PeerID != hostID ||
		related[0].Kind != "has_network_interface" || related[0].Direction != "incoming" {
		t.Fatalf("unexpected incoming relationship: %+v", related)
	}
	var properties struct {
		MTU int `json:"mtu"`
	}
	if err := json.Unmarshal(network.Attributes, &properties); err != nil || properties.MTU != 1500 {
		t.Fatalf("unexpected network attributes: %s (%v)", network.Attributes, err)
	}

	host := read(owner, hostID, http.StatusOK)
	if !host.ObservedInLatestSnapshot || host.RelationshipTotal != interfaceCount || len(host.Relationships) != database.AssetRelationshipPageSize {
		t.Fatalf("unexpected related asset count on page 1: %d / %d", len(host.Relationships), host.RelationshipTotal)
	}
	if edge := host.Relationships[0]; edge.PeerID != interfaceID || edge.Direction != "outgoing" {
		t.Fatalf("unexpected first outgoing relationship: %+v", edge)
	}
	next := read(owner, hostID+"?related_page=2", http.StatusOK)
	if next.RelationshipPage != 2 || len(next.Relationships) != 2 || next.Relationships[0].PeerName != "iface-50" {
		t.Fatalf("unexpected page 2: %+v", next.Relationships)
	}

	if _, err := env.DB.Pool.Exec(ctx, `
		UPDATE agent_inventory SET collected_at = $2, received_at = $2, report = '{"network_inventory":{}}'
		WHERE agent_id = $1
	`, agent, latest.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	read(owner, interfaceID, http.StatusNotFound)
	if empty := read(owner, hostID, http.StatusOK); empty.RelationshipTotal != 0 || len(empty.Relationships) != 0 {
		t.Fatalf("retired peer was visible: %+v", empty.Relationships)
	}
	if _, err := env.DB.Pool.Exec(ctx, "UPDATE agents SET organization_id = $1 WHERE id = $2", otherOrganization, agent); err != nil {
		t.Fatal(err)
	}
	read(owner, hostID, http.StatusNotFound)
	read(viewer, hostID, http.StatusNotFound)
}
