package integration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

type fleetReportResponse struct {
	Days  int `json:"days"`
	Scope struct {
		OrganizationID   *string `json:"organization_id"`
		OrganizationName string  `json:"organization_name"`
		AllOrganizations bool    `json:"all_organizations"`
		HeartbeatSeconds int     `json:"heartbeat_window_seconds"`
		FreshnessHours   int     `json:"freshness_window_hours"`
	} `json:"scope"`
	Devices struct {
		Total        int  `json:"total"`
		Online       int  `json:"online"`
		Offline      int  `json:"offline"`
		Pending      int  `json:"pending"`
		Other        int  `json:"other"`
		Servers      int  `json:"servers"`
		Workstations int  `json:"workstations"`
		Undetermined int  `json:"undetermined"`
		Available    bool `json:"available"`
	} `json:"devices"`
	Inventory struct {
		Fresh        int        `json:"fresh"`
		Stale        int        `json:"stale"`
		Missing      int        `json:"missing"`
		NewestAt     *time.Time `json:"newest_at"`
		FreshPercent int        `json:"fresh_percent"`
		Available    bool       `json:"available"`
	} `json:"inventory"`
	Vulnerabilities struct {
		HostScans       int  `json:"host_scans"`
		ImageScans      int  `json:"image_scans"`
		HostsSeen       int  `json:"hosts_seen"`
		HostsUnscanned  int  `json:"hosts_unscanned"`
		Critical        int  `json:"critical"`
		High            int  `json:"high"`
		Medium          int  `json:"medium"`
		Low             int  `json:"low"`
		Unknown         int  `json:"unknown"`
		Excepted        int  `json:"excepted"`
		Available       bool `json:"available"`
		ScanDataPresent bool `json:"scan_data_present"`
	} `json:"vulnerabilities"`
	Trend struct {
		Days []struct {
			Day      string `json:"day"`
			Enrolled int    `json:"enrolled"`
			Scans    int    `json:"scans"`
		} `json:"days"`
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
	} `json:"trend"`
}

func (env *TestEnvironment) readFleetReport(t *testing.T, user *TestUser, query string) (int, fleetReportResponse) {
	t.Helper()
	resp := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/reports/fleet"+query, user)
	defer resp.Body.Close()
	var report fleetReportResponse
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
			t.Fatalf("decode fleet report: %v", err)
		}
	}
	return resp.StatusCode, report
}

// TestFleetReportScopeAndEmptyStates covers the manager summary: tenant and
// organization isolation, the organization filter, availability counters built
// from real rows, and the rule that missing data is reported as missing instead
// of as a healthy zero.
func TestFleetReportScopeAndEmptyStates(t *testing.T) {
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	ctx := t.Context()

	tenant := env.CreateTestTenant(t, "Fleet Tenant")
	externalTenant := env.CreateTestTenant(t, "Fleet External Tenant")
	east := env.CreateTestOrganization(t, tenant, "Fleet East")
	west := env.CreateTestOrganization(t, tenant, "Fleet West")
	emptyOrg := env.CreateTestOrganization(t, tenant, "Fleet Empty")
	externalOrg := env.CreateTestOrganization(t, externalTenant, "Fleet External")

	eastAgent := env.CreateTestAgent(t, tenant, east, "east-server")
	westAgent := env.CreateTestAgent(t, tenant, west, "west-workstation")
	pendingAgent := env.CreateTestAgent(t, tenant, east, "east-pending")
	externalAgent := env.CreateTestAgent(t, externalTenant, externalOrg, "external-server")

	viewer := env.CreateTestUser(t, tenant, "fleet-viewer", "fleet-viewer@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, east, "org_viewer")
	admin := env.CreateTestUser(t, tenant, "fleet-admin", "fleet-admin@example.test", "admin")
	env.LoginUser(t, viewer)
	env.LoginUser(t, admin)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := env.DB.Pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	exec(`UPDATE agents SET status = 'active', platform = 'linux', os_name = 'Ubuntu 24.04 LTS',
		last_heartbeat = now() WHERE id = $1`, eastAgent)
	exec(`UPDATE agents SET status = 'active', platform = 'windows', os_name = 'Windows 11 Pro',
		last_heartbeat = now() - interval '1 hour' WHERE id = $1`, westAgent)
	exec(`UPDATE agents SET status = 'pending', platform = 'linux', os_name = 'Debian 12'
		WHERE id = $1`, pendingAgent)
	exec(`UPDATE agents SET status = 'active', platform = 'windows', os_name = 'Windows Server 2022',
		last_heartbeat = now() WHERE id = $1`, externalAgent)

	// Fresh inventory for the online host, outdated for the offline one, none for pending.
	exec(`INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, received_at, report)
		VALUES ($1, $2, $3, now(), now(), '{"operating_system":{"name":"Ubuntu 24.04.1 LTS"}}')`,
		eastAgent, tenant, east)
	exec(`INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, received_at, report)
		VALUES ($1, $2, $3, now() - interval '3 days', now() - interval '3 days', '{}')`,
		westAgent, tenant, west)

	// One visible host asset with a scanned critical finding. Existing graph rows
	// created by the fixtures are removed first so the host counters are exact.
	exec(`DELETE FROM inventory_assets WHERE agent_id = ANY(ARRAY[$1,$2,$3]::uuid[])`,
		eastAgent, westAgent, pendingAgent)
	var eastAsset, externalAsset string
	if err := env.DB.Pool.QueryRow(ctx, `
		INSERT INTO inventory_assets (agent_id, tenant_id, organization_id, provider, kind, identity_hash,
			external_id, name, attributes, observed_at, received_at)
		VALUES ($1, $2, $3, 'agent', 'host', sha256(convert_to('east-server','UTF8')),
			'{"hostname":"east-server"}', 'east-server', '{}', now(), now())
		RETURNING id`, eastAgent, tenant, east).Scan(&eastAsset); err != nil {
		t.Fatalf("insert host asset: %v", err)
	}
	if err := env.DB.Pool.QueryRow(ctx, `
		INSERT INTO inventory_assets (agent_id, tenant_id, organization_id, provider, kind, identity_hash,
			external_id, name, attributes, observed_at, received_at)
		VALUES ($1, $2, $3, 'agent', 'host', sha256(convert_to('external-server','UTF8')),
			'{"hostname":"external-server"}', 'external-server', '{}', now(), now())
		RETURNING id`, externalAgent, externalTenant, externalOrg).Scan(&externalAsset); err != nil {
		t.Fatalf("insert external asset: %v", err)
	}
	exec(`INSERT INTO trivy_host_scans (asset_id, os_family, os_version, package_source, package_count,
		package_fingerprint, inventory_observed_at, scanned_at, imported_at, findings)
		VALUES ($1, 'ubuntu', '24.04', 'dpkg', 1, sha256(convert_to('pkg','UTF8')), now(), now(), now(),
		'[{"vulnerability_id":"CVE-2026-0001","package":"openssl","installed_version":"1.0","fixed_version":"1.1","severity":"CRITICAL"},
		  {"vulnerability_id":"CVE-2026-0002","package":"curl","installed_version":"1.0","fixed_version":"1.1","severity":"HIGH"}]')`,
		eastAsset)
	exec(`INSERT INTO trivy_host_scans (asset_id, os_family, os_version, package_source, package_count,
		package_fingerprint, inventory_observed_at, scanned_at, imported_at, findings)
		VALUES ($1, 'windows', '2022', 'dpkg', 1, sha256(convert_to('pkg','UTF8')), now(), now(), now(),
		'[{"vulnerability_id":"CVE-2026-9999","package":"iis","installed_version":"1.0","fixed_version":"1.1","severity":"CRITICAL"}]')`,
		externalAsset)

	// An administrator sees the whole tenant and both device classes.
	status, all := env.readFleetReport(t, admin, "")
	if status != http.StatusOK {
		t.Fatalf("admin report status %d", status)
	}
	if !all.Scope.AllOrganizations || all.Scope.OrganizationID != nil {
		t.Fatalf("admin scope: %+v", all.Scope)
	}
	if all.Devices.Total != 3 || all.Devices.Online != 1 || all.Devices.Offline != 1 || all.Devices.Pending != 1 {
		t.Fatalf("devices: %+v", all.Devices)
	}
	// States must account for every device, with no silent remainder.
	if sum := all.Devices.Online + all.Devices.Offline + all.Devices.Pending + all.Devices.Other; sum != all.Devices.Total {
		t.Fatalf("device states do not add up: %+v", all.Devices)
	}
	if all.Devices.Servers != 2 || all.Devices.Workstations != 1 || all.Devices.Undetermined != 0 {
		t.Fatalf("device classes: %+v", all.Devices)
	}
	if all.Inventory.Fresh != 1 || all.Inventory.Stale != 1 || all.Inventory.Missing != 1 || !all.Inventory.Available {
		t.Fatalf("inventory: %+v", all.Inventory)
	}
	if all.Inventory.FreshPercent != 33 {
		t.Fatalf("fresh percent %d", all.Inventory.FreshPercent)
	}
	// Only the tenant host is visible: the external critical finding must be absent.
	if all.Vulnerabilities.Critical != 1 || all.Vulnerabilities.High != 1 {
		t.Fatalf("vulnerabilities: %+v", all.Vulnerabilities)
	}
	if all.Vulnerabilities.HostsSeen != 1 || all.Vulnerabilities.HostsUnscanned != 0 {
		t.Fatalf("host scan coverage: %+v", all.Vulnerabilities)
	}
	if !all.Vulnerabilities.ScanDataPresent {
		t.Fatal("scan data not detected")
	}
	if !all.Trend.Available {
		t.Fatalf("enrolment history should be available: %+v", all.Trend)
	}

	// The organization filter narrows the same numbers.
	status, eastOnly := env.readFleetReport(t, admin, "?organization_id="+east)
	if status != http.StatusOK || eastOnly.Devices.Total != 2 || eastOnly.Devices.Pending != 1 {
		t.Fatalf("east scope: status %d, devices %+v", status, eastOnly.Devices)
	}
	if eastOnly.Scope.OrganizationName != "Fleet East" || eastOnly.Scope.AllOrganizations {
		t.Fatalf("east scope metadata: %+v", eastOnly.Scope)
	}

	// A viewer outside West cannot read it, and a foreign tenant organization is
	// never revealed: both answer 404 rather than 403.
	if status, _ := env.readFleetReport(t, viewer, "?organization_id="+west); status != http.StatusNotFound {
		t.Fatalf("viewer west status %d, want 404", status)
	}
	if status, _ := env.readFleetReport(t, admin, "?organization_id="+externalOrg); status != http.StatusNotFound {
		t.Fatalf("foreign organization status %d, want 404", status)
	}
	if status, _ := env.readFleetReport(t, admin, "?organization_id=00000000-0000-4000-8000-000000000000"); status != http.StatusNotFound {
		t.Fatalf("unknown organization status %d, want 404", status)
	}

	// A viewer without an organization filter is limited by membership in SQL.
	status, viewerReport := env.readFleetReport(t, viewer, "")
	if status != http.StatusOK {
		t.Fatalf("viewer report status %d", status)
	}
	if viewerReport.Devices.Total != 2 || viewerReport.Devices.Servers != 2 || viewerReport.Devices.Workstations != 0 {
		t.Fatalf("viewer scope leaked other organizations: %+v", viewerReport.Devices)
	}
	if viewerReport.Vulnerabilities.Critical != 1 {
		t.Fatalf("viewer critical %d", viewerReport.Vulnerabilities.Critical)
	}

	// An empty organization reports missing data, not a healthy zero.
	status, empty := env.readFleetReport(t, admin, "?organization_id="+emptyOrg)
	if status != http.StatusOK {
		t.Fatalf("empty scope status %d", status)
	}
	if empty.Devices.Total != 0 || empty.Devices.Available {
		t.Fatalf("empty devices: %+v", empty.Devices)
	}
	if empty.Inventory.Available || empty.Inventory.Fresh != 0 {
		t.Fatalf("empty inventory: %+v", empty.Inventory)
	}
	if empty.Vulnerabilities.ScanDataPresent || empty.Vulnerabilities.Available {
		t.Fatalf("empty vulnerabilities: %+v", empty.Vulnerabilities)
	}
	if empty.Trend.Available || empty.Trend.Reason != "no_history" || len(empty.Trend.Days) != 0 {
		t.Fatalf("empty trend: %+v", empty.Trend)
	}
}

// TestFleetReportRequiresSession proves the endpoint is not reachable without an
// authenticated session, and that the HTML page renders for a signed-in user.
func TestFleetReportRequiresSession(t *testing.T) {
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)

	// An anonymous request must not receive report data. Redirects are not
	// followed here, so a login redirect is visible instead of being resolved to
	// a template lookup that depends on the working directory.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	response, err := client.Get(env.Server.URL + "/api/v1/reports/fleet")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	// The middleware answers 401 for API clients and redirects (302/303) for
	// browser navigation; either way no report data may be returned.
	if response.StatusCode != http.StatusUnauthorized &&
		(response.StatusCode < 300 || response.StatusCode >= 400) {
		t.Fatalf("anonymous status %d", response.StatusCode)
	}

	tenant := env.CreateTestTenant(t, "Fleet Page Tenant")
	viewer := env.CreateTestUser(t, tenant, "fleet-page-viewer", "fleet-page@example.test", "viewer")
	env.LoginUser(t, viewer)
	// Templates resolve relative to the module root, as in organization_scope_test.
	t.Chdir("../..")
	page := env.MakeAuthenticatedRequest(t, http.MethodGet, "/reports/fleet", viewer)
	defer page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Fatalf("page status %d", page.StatusCode)
	}
}
