package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/security"
)

func testTrivySBOM(t *testing.T, env *TestEnvironment, agentID, tenant, org, assetID, imageID, manifestDigest string) {
	t.Helper()
	writer := env.CreateTestUser(t, tenant, "sbom-writer", "sbom-writer@example.test", "operator")
	env.AddUserToOrganization(t, writer.ID, org, "org_user")
	reader := env.CreateTestUser(t, tenant, "sbom-reader", "sbom-reader@example.test", "viewer")
	env.AddUserToOrganization(t, reader.ID, org, "org_viewer")
	readOnlyOperator := env.CreateTestUser(t, tenant, "sbom-read-only-operator", "sbom-read-only@example.test", "operator")
	env.AddUserToOrganization(t, readOnlyOperator.ID, org, "org_viewer")
	outsider := env.CreateTestUser(t, tenant, "sbom-outsider", "sbom-outsider@example.test", "operator")
	for _, user := range []*TestUser{writer, reader, readOnlyOperator, outsider} {
		env.LoginUser(t, user)
	}

	path := "/api/v1/agents/" + agentID + "/assets/" + assetID + "/sbom/trivy"
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(user *TestUser, method, input string, expected int) database.TrivySBOMRecord {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, env.Server.URL+path, strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "session_token", Value: user.SessionToken})
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != expected {
			output, _ := io.ReadAll(response.Body)
			t.Fatalf("%s SBOM: status = %d, want %d (%s)", method, response.StatusCode, expected, output)
		}
		var record database.TrivySBOMRecord
		if expected == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&record); err != nil {
				t.Fatal(err)
			}
		}
		return record
	}
	document := func(config, manifest, entries string) string {
		return fmt.Sprintf(`{"bomFormat":"CycloneDX","specVersion":"1.6","metadata":{
			"timestamp":"2026-12-01T10:00:00Z",
			"component":{"type":"container","properties":[%s
				{"name":"aquasecurity:trivy:RepoDigest","value":"example@%s"}]}
		},"components":%s}`, config, manifest, entries)
	}
	config := func(digest string) string {
		return fmt.Sprintf(`{"name":"aquasecurity:trivy:ImageID","value":"%s"},`, digest)
	}
	var entries []string
	entries = append(entries, `{"type":"library","name":"libexample","version":"1","purl":"pkg:deb/debian/libexample@1?arch=amd64&repository_url=private-fixture-value"}`)
	for i := range database.ImageSoftwarePageSize + 1 {
		entries = append(entries, fmt.Sprintf(`{"type":"library","name":"other-%02d","version":"2"}`, i))
	}
	components := "[" + strings.Join(entries, ",") + "]"
	valid := document(config(imageID), manifestDigest, components)

	softwarePath := "/api/v1/assets/" + assetID + "/software"
	readSoftware := func(user *TestUser, query string, expected int) database.ImageSoftwarePage {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, softwarePath+query, user)
		defer response.Body.Close()
		if response.StatusCode != expected {
			t.Fatalf("get software %q: status = %d, want %d", query, response.StatusCode, expected)
		}
		var page database.ImageSoftwarePage
		if expected == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&page); err != nil {
				t.Fatal(err)
			}
			if page.Components == nil {
				t.Fatal("expected a software component array")
			}
		}
		return page
	}

	readSoftware(reader, "", http.StatusNotFound)
	request(reader, http.MethodGet, "", http.StatusNotFound)
	request(reader, http.MethodPut, valid, http.StatusForbidden)
	request(readOnlyOperator, http.MethodPut, valid, http.StatusNotFound)
	request(outsider, http.MethodPut, valid, http.StatusNotFound)
	request(writer, http.MethodPut, valid+valid, http.StatusBadRequest)
	request(writer, http.MethodPut, valid+strings.Repeat(" ", security.MaxTrivySBOMBytes), http.StatusRequestEntityTooLarge)
	request(writer, http.MethodPut, document(config("sha256:"+strings.Repeat("c", 64)), manifestDigest, components), http.StatusUnprocessableEntity)
	saved := request(writer, http.MethodPut, valid, http.StatusOK)
	if saved.AssetID != assetID || saved.ImageDigest != imageID || saved.GeneratedAt == nil || saved.ImportedAt.IsZero() ||
		saved.ComponentCount != len(entries) || saved.SpecVersion != "1.6" {
		t.Fatalf("unexpected SBOM metadata: %+v", saved)
	}
	request(outsider, http.MethodGet, "", http.StatusNotFound)
	stored := request(readOnlyOperator, http.MethodGet, "", http.StatusOK)
	var packages []security.SBOMComponent
	if err := json.Unmarshal(stored.Components, &packages); err != nil {
		t.Fatal(err)
	}
	if len(packages) != len(entries) || packages[0].PURL != "pkg:deb/debian/libexample@1?arch=amd64" ||
		strings.Contains(string(stored.Components), "private-fixture") {
		t.Fatalf("unexpected image packages: %s", stored.Components)
	}
	if _, err := env.DB.Pool.Exec(t.Context(), `
		UPDATE trivy_image_scans SET findings = '[
			{"package":"libexample","installed_version":"1","ecosystem":"deb","vulnerability_id":"CVE-FIXTURE-1"},
			{"package":"libexample","installed_version":"1","ecosystem":"deb","vulnerability_id":"CVE-FIXTURE-1"},
			{"package":"libexample","installed_version":"1","ecosystem":"deb","vulnerability_id":"CVE-FIXTURE-2"},
			{"package":"libexample","installed_version":"2","ecosystem":"deb","vulnerability_id":"CVE-OTHER-VERSION"},
			{"package":"libexample","installed_version":"1","ecosystem":"npm","vulnerability_id":"CVE-OTHER-ECOSYSTEM"}
		]'::jsonb WHERE asset_id = $1
	`, assetID); err != nil {
		t.Fatal(err)
	}
	readSoftware(outsider, "", http.StatusNotFound)
	readSoftware(reader, "?page=0", http.StatusBadRequest)
	readSoftware(reader, "?q=%00", http.StatusBadRequest)
	firstPage := readSoftware(reader, "", http.StatusOK)
	if firstPage.Total != int64(len(entries)) || firstPage.Filtered != int64(len(entries)) ||
		len(firstPage.Components) != database.ImageSoftwarePageSize || firstPage.Components[0].MatchingFindings != 2 {
		t.Fatalf("unexpected first software page or matching findings: %+v", firstPage)
	}
	secondPage := readSoftware(reader, "?page=2", http.StatusOK)
	if secondPage.Page != 2 || len(secondPage.Components) != len(entries)-len(firstPage.Components) ||
		secondPage.Components[0].Name == firstPage.Components[len(firstPage.Components)-1].Name {
		t.Fatalf("unexpected second software page: %+v", secondPage)
	}
	searched := readSoftware(reader, "?q=LIBEXAMPLE", http.StatusOK)
	if searched.Filtered != 1 || len(searched.Components) != 1 || searched.Components[0].Name != "libexample" ||
		searched.Components[0].MatchingFindings != 2 || searched.ScanImported == nil {
		t.Fatalf("unexpected software search and match: %+v", searched)
	}

	detailResponse := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/assets/"+assetID, reader)
	defer detailResponse.Body.Close()
	AssertHTTPStatus(t, detailResponse, http.StatusOK)
	var detail database.AssetDetail
	if err := json.NewDecoder(detailResponse.Body).Decode(&detail); err != nil || !detail.HasTrivySBOM {
		t.Fatalf("image details did not show SBOM availability: %+v (%v)", detail, err)
	}
	replacement := request(writer, http.MethodPut, document("", manifestDigest, "[]"), http.StatusOK)
	if replacement.ComponentCount != 0 || replacement.ImageDigest != manifestDigest || string(replacement.Components) != "[]" {
		t.Fatalf("unexpected empty replacement: %+v", replacement)
	}
	if empty := readSoftware(reader, "", http.StatusOK); empty.Total != 0 || len(empty.Components) != 0 {
		t.Fatalf("software view did not reflect the empty replacement: %+v", empty)
	}
	var audited int
	err := env.DB.Pool.QueryRow(t.Context(), "SELECT count(*) FROM audit_log WHERE action = 'import_trivy_sbom' AND resource_id = $1", assetID).Scan(&audited)
	if err != nil || audited != 2 {
		t.Fatalf("got %d SBOM audit entries, want 2 (%v)", audited, err)
	}
}
