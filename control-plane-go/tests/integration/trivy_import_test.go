package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/security"
)

func testTrivyImport(t *testing.T, env *TestEnvironment, agentID, tenant, org, assetID, imageID, manifestDigest string) {
	t.Helper()
	operator := env.CreateTestUser(t, tenant, "scan-operator", "scan@example.test", "operator")
	env.AddUserToOrganization(t, operator.ID, org, "org_user")
	env.LoginUser(t, operator)
	viewer := env.CreateTestUser(t, tenant, "scan-viewer", "scan-viewer@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, org, "org_viewer")
	env.LoginUser(t, viewer)
	readOnlyOperator := env.CreateTestUser(t, tenant, "scan-read-only-operator", "scan-read-only@example.test", "operator")
	env.AddUserToOrganization(t, readOnlyOperator.ID, org, "org_viewer")
	env.LoginUser(t, readOnlyOperator)
	outsider := env.CreateTestUser(t, tenant, "scan-outsider", "scan-outsider@example.test", "operator")
	env.LoginUser(t, outsider)

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	path := env.Server.URL + "/api/v1/agents/" + agentID + "/assets/" + assetID + "/scans/trivy"
	request := func(user *TestUser, method string, payload any, want int) []byte {
		t.Helper()
		var body []byte
		if payload != nil {
			var err error
			body, err = json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
		}
		req, err := http.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "session_token", Value: user.SessionToken})
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		AssertHTTPStatus(t, resp, want)
		result, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	report := map[string]any{
		"SchemaVersion": 2, "ArtifactType": "container_image",
		"ArtifactName": "registry.example.test/example@" + manifestDigest,
		"Metadata":     map[string]string{"ImageID": "sha256:" + strings.Repeat("c", 64)},
		"Results": []map[string]any{
			{
				"Class": "os-pkgs", "Type": "debian",
				"Vulnerabilities": []map[string]string{
					{"VulnerabilityID": "CVE-TEST", "PkgName": "test", "InstalledVersion": "1", "FixedVersion": "2", "Severity": "MEDIUM"},
					{"VulnerabilityID": "CVE-NO-FIX", "PkgName": "test-a", "InstalledVersion": "1", "Severity": "CRITICAL"},
					{"VulnerabilityID": "CVE-HAS-FIX", "PkgName": "test-b", "InstalledVersion": "1", "FixedVersion": "2", "Severity": "CRITICAL"},
				},
			},
			{"Class": "secret", "Secrets": []map[string]string{{"Match": "private-fixture-string"}}},
		},
	}
	readSummary := func(user *TestUser, query string, want int) database.TrivySummary {
		t.Helper()
		resp := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/security/trivy/summary"+query, user)
		defer resp.Body.Close()
		AssertHTTPStatus(t, resp, want)
		var summary database.TrivySummary
		if want == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&summary); err != nil {
				t.Fatal(err)
			}
		}
		return summary
	}
	if summary := readSummary(viewer, "", http.StatusOK); summary.ImageAssets != 1 || summary.ScannedImages != 0 {
		t.Fatalf("unexpected coverage before import: %+v", summary)
	}
	request(viewer, http.MethodGet, nil, http.StatusNotFound)
	request(viewer, http.MethodPut, report, http.StatusForbidden)
	request(readOnlyOperator, http.MethodPut, report, http.StatusNotFound)
	request(outsider, http.MethodPut, report, http.StatusNotFound)
	request(operator, http.MethodPut, report, http.StatusUnprocessableEntity)
	report["Metadata"] = map[string]string{"ImageID": imageID}
	request(operator, http.MethodPut, report, http.StatusOK)
	request(outsider, http.MethodGet, nil, http.StatusNotFound)
	data := request(viewer, http.MethodGet, nil, http.StatusOK)
	var stored database.TrivyScanRecord
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	var findings []security.Finding
	if err := json.Unmarshal(stored.Findings, &findings); err != nil {
		t.Fatal(err)
	}
	if stored.AssetID != assetID || stored.ImageDigest != imageID || stored.ImportedAt.IsZero() ||
		len(findings) != 3 || findings[0].VulnerabilityID != "CVE-TEST" || bytes.Contains(data, []byte("private-fixture-string")) {
		t.Fatal("unexpected persisted report")
	}

	summary := readSummary(viewer, "?organization_id="+org, http.StatusOK)
	counts, ranked := summary.Severity, summary.Findings
	if summary.ImageAssets != 1 || summary.ScannedImages != 1 || counts.Critical != 2 || counts.Medium != 1 ||
		len(ranked) != 3 || ranked[0].VulnerabilityID != "CVE-HAS-FIX" || ranked[2].VulnerabilityID != "CVE-TEST" {
		t.Fatalf("unexpected scan coverage or prioritization: %+v, %+v", counts, ranked)
	}
	if summary := readSummary(outsider, "", http.StatusOK); summary.ImageAssets != 0 || summary.ScannedImages != 0 ||
		len(summary.Findings) != 0 {
		t.Fatal("summary returned another organization's findings")
	}
	readSummary(outsider, "?organization_id="+org, http.StatusNotFound)
	t.Run("finding exceptions", func(t *testing.T) {
		testTrivyExceptions(t, env, tenant, org, assetID, viewer, operator)
	})

	delete(report, "Metadata")
	report["Results"] = []map[string]string{{"Class": "os-pkgs", "Type": "debian"}}
	request(operator, http.MethodPut, report, http.StatusOK)
	data = request(viewer, http.MethodGet, nil, http.StatusOK)
	if err := json.Unmarshal(data, &stored); err != nil || stored.ImageDigest != manifestDigest || string(stored.Findings) != "[]" {
		t.Fatalf("clean qualified scan did not replace previous findings: %v", err)
	}
	if summary := readSummary(viewer, "", http.StatusOK); summary.ScannedImages != 1 || len(summary.Findings) != 0 {
		t.Fatal("summary did not reflect clean scan")
	}
	var audited int
	err := env.DB.Pool.QueryRow(t.Context(), "SELECT count(*) FROM audit_log WHERE action = 'import_trivy' AND resource_id = $1", assetID).Scan(&audited)
	if err != nil || audited != 2 {
		t.Fatalf("got %d audit entries, want 2 (%v)", audited, err)
	}
}
