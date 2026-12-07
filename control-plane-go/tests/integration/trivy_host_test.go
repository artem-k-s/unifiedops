package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ai-devops/control-plane/internal/database"
)

func TestTrivyHostReportBindsTheExactCurrentPackageSet(t *testing.T) {
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	ctx := t.Context()
	tenant := env.CreateTestTenant(t, "Host Scan Tenant")
	otherTenant := env.CreateTestTenant(t, "Foreign Scan Tenant")
	organization := env.CreateTestOrganization(t, tenant, "Host Scan Owners")
	agent := env.CreateTestAgent(t, tenant, organization, "verified-scan-host")

	operator := env.CreateTestUser(t, tenant, "host-scan-operator", "host-operator@example.test", "operator")
	env.AddUserToOrganization(t, operator.ID, organization, "org_user")
	reader := env.CreateTestUser(t, tenant, "host-scan-reader", "host-reader@example.test", "viewer")
	env.AddUserToOrganization(t, reader.ID, organization, "org_viewer")
	readOnly := env.CreateTestUser(t, tenant, "host-scan-read-only", "host-read-only@example.test", "operator")
	env.AddUserToOrganization(t, readOnly.ID, organization, "org_viewer")
	foreign := env.CreateTestUser(t, otherTenant, "host-scan-foreign", "host-foreign@example.test", "admin")
	for _, user := range []*TestUser{operator, reader, readOnly, foreign} {
		env.LoginUser(t, user)
	}

	observed := time.Now().UTC().Truncate(time.Microsecond)
	packages := `{"package_inventory":{"packages":[
		{"source":"dpkg","name":"libhost","version":"2:1.0-1","architecture":"amd64"},
		{"source":"dpkg","name":"base-host","version":"4","architecture":"all"},
		{"source":"rpm","name":"separate-source","version":"5","architecture":"noarch"}
	]}}`
	store := func(at time.Time, report string) {
		t.Helper()
		if _, err := env.DB.Pool.Exec(ctx, `
			INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, received_at, report)
			VALUES ($1, $2, $3, $4, $4, $5)
			ON CONFLICT (agent_id) DO UPDATE SET report = EXCLUDED.report, collected_at = EXCLUDED.collected_at, received_at = EXCLUDED.received_at
		`, agent, tenant, organization, at, report); err != nil {
			t.Fatal(err)
		}
	}
	store(observed, packages)
	var host string
	if err := env.DB.Pool.QueryRow(ctx, "SELECT id FROM inventory_assets WHERE agent_id = $1 AND kind = 'host'", agent).Scan(&host); err != nil {
		t.Fatal(err)
	}

	report := `{
		"SchemaVersion":2, "ArtifactType":"filesystem", "ArtifactName":"/private-fixture-root",
		"CreatedAt":"2026-12-01T10:00:00Z",
		"Metadata":{"OS":{"Family":"debian","Name":"13.7"}},
		"Results":[{"Class":"os-pkgs","Type":"debian","Packages":[
			{"Name":"base-host","Version":"4","Arch":"all"},
			{"Name":"libhost","Version":"1.0","Epoch":2,"Release":"1","Arch":"amd64"}
		],"Vulnerabilities":[
			{"VulnerabilityID":"CVE-ROOTFS-FIXTURE","PkgName":"libhost","InstalledVersion":"2:1.0-1","FixedVersion":"2:1.0-2","Severity":"HIGH"}
		]}]
	}`
	path := "/api/v1/agents/" + agent + "/assets/" + host + "/scans/trivy/rootfs"
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(user *TestUser, method, query, body string, status int) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, env.Server.URL+path+query, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "session_token", Value: user.SessionToken})
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		output, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Fatalf("%s host scan: got %d, want %d: %s (%v)", method, resp.StatusCode, status, output, err)
		}
		return output
	}
	read := func(query string) database.TrivyHostFindingsPage {
		t.Helper()
		data := request(reader, http.MethodGet, query, "", http.StatusOK)
		var page database.TrivyHostFindingsPage
		if err := json.Unmarshal(data, &page); err != nil || page.Findings == nil || bytes.Contains(data, []byte("private-fixture-root")) {
			t.Fatalf("invalid normalized host findings: %s (%v)", data, err)
		}
		return page
	}

	readFixes := func(user *TestUser, query string, status int) database.TrivyFixPage {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/security/trivy/fixes"+query, user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, status)
		var fixes database.TrivyFixPage
		if status == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&fixes); err != nil {
				t.Fatal(err)
			}
			if fixes.Candidates == nil {
				t.Fatal("expected an array for fix candidates")
			}
		}
		return fixes
	}

	request(reader, http.MethodGet, "", "", http.StatusNotFound)
	request(reader, http.MethodPut, "", report, http.StatusForbidden)
	request(readOnly, http.MethodPut, "", report, http.StatusNotFound)
	request(foreign, http.MethodPut, "", report, http.StatusNotFound)
	request(operator, http.MethodPut, "", strings.Replace(report, `"Arch":"amd64"`, `"Arch":"arm64"`, 1), http.StatusUnprocessableEntity)
	request(operator, http.MethodPut, "", strings.Replace(report, `{"Name":"base-host","Version":"4","Arch":"all"},`, "", 1), http.StatusUnprocessableEntity)
	data := request(operator, http.MethodPut, "", report, http.StatusOK)
	var saved database.TrivyHostScanRecord
	if err := json.Unmarshal(data, &saved); err != nil || saved.AssetID != host || saved.AgentID != agent ||
		saved.PackageSource != "dpkg" || saved.PackageCount != 2 || saved.FindingCount != 1 ||
		!saved.InventoryObservedAt.Equal(observed) || !saved.CurrentInventory {
		t.Fatalf("unexpected host import: %+v (%v)", saved, err)
	}
	request(foreign, http.MethodGet, "", "", http.StatusNotFound)
	request(reader, http.MethodGet, "?page=0", "", http.StatusBadRequest)
	if page := read("?q=cve-rootfs"); page.Filtered != 1 || len(page.Findings) != 1 || page.Findings[0].InstalledVersion != "2:1.0-1" {
		t.Fatalf("unexpected report lookup: %+v", page)
	}
	if page := read("?page=2"); len(page.Findings) != 0 || !page.CurrentInventory {
		t.Fatalf("unexpected continuation: %+v", page)
	}

	fixes := readFixes(reader, "?kind=host&q=LIBHOST", http.StatusOK)
	if fixes.Total != 1 || len(fixes.Candidates) != 1 || fixes.Candidates[0].FixedVersion != "2:1.0-2" ||
		fixes.Candidates[0].AssetID != host || fixes.Candidates[0].FindingCount != 1 {
		t.Fatalf("unexpected current host fix: %+v", fixes)
	}
	readFixes(foreign, "?organization_id="+organization, http.StatusNotFound)
	readFixes(reader, "?kind=service", http.StatusBadRequest)
	if outside := readFixes(foreign, "", http.StatusOK); outside.Total != 0 {
		t.Fatalf("foreign tenant saw host fixes: %+v", outside)
	}

	store(observed.Add(time.Minute), `{"hardware":{"cpu_count":3}}`)
	request(operator, http.MethodPut, "", report, http.StatusUnprocessableEntity)
	if page := read(""); page.CurrentInventory || page.FindingCount != 1 {
		t.Fatalf("omitted package data should preserve historical report status: %+v", page)
	}
	store(observed.Add(2*time.Minute), packages)
	if page := read(""); !page.CurrentInventory {
		t.Fatalf("unchanged package evidence should match again: %+v", page)
	}
	store(observed.Add(3*time.Minute), strings.Replace(packages, "2:1.0-1", "2:1.0-2", 1))
	if page := read(""); page.CurrentInventory || page.FindingCount != 1 {
		t.Fatalf("changed packages should mark a historical report: %+v", page)
	}
	if stale := readFixes(reader, "?kind=host", http.StatusOK); stale.Total != 0 {
		t.Fatalf("historical host report supplied a fix candidate: %+v", stale)
	}
	var audited int
	err := env.DB.Pool.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE action = 'import_trivy_host' AND resource_id = $1", host).Scan(&audited)
	if err != nil || audited != 1 {
		t.Fatalf("got %d accepted host report audit events, want 1 (%v)", audited, err)
	}
}
