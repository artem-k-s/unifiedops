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
	components := `[{"type":"library","name":"libexample","version":"1","purl":"pkg:deb/debian/libexample@1?arch=amd64&repository_url=private-fixture-value"}]`
	valid := document(config(imageID), manifestDigest, components)

	request(reader, http.MethodGet, "", http.StatusNotFound)
	request(reader, http.MethodPut, valid, http.StatusForbidden)
	request(readOnlyOperator, http.MethodPut, valid, http.StatusNotFound)
	request(outsider, http.MethodPut, valid, http.StatusNotFound)
	request(writer, http.MethodPut, valid+valid, http.StatusBadRequest)
	request(writer, http.MethodPut, valid+strings.Repeat(" ", security.MaxTrivySBOMBytes), http.StatusRequestEntityTooLarge)
	request(writer, http.MethodPut, document(config("sha256:"+strings.Repeat("c", 64)), manifestDigest, components), http.StatusUnprocessableEntity)
	saved := request(writer, http.MethodPut, valid, http.StatusOK)
	if saved.AssetID != assetID || saved.ImageDigest != imageID || saved.GeneratedAt == nil || saved.ImportedAt.IsZero() ||
		saved.ComponentCount != 1 || saved.SpecVersion != "1.6" {
		t.Fatalf("unexpected SBOM metadata: %+v", saved)
	}
	request(outsider, http.MethodGet, "", http.StatusNotFound)
	stored := request(readOnlyOperator, http.MethodGet, "", http.StatusOK)
	var packages []security.SBOMComponent
	if err := json.Unmarshal(stored.Components, &packages); err != nil {
		t.Fatal(err)
	}
	if len(packages) != 1 || packages[0].PURL != "pkg:deb/debian/libexample@1?arch=amd64" ||
		strings.Contains(string(stored.Components), "private-fixture") {
		t.Fatalf("unexpected image packages: %s", stored.Components)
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
	var audited int
	err := env.DB.Pool.QueryRow(t.Context(), "SELECT count(*) FROM audit_log WHERE action = 'import_trivy_sbom' AND resource_id = $1", assetID).Scan(&audited)
	if err != nil || audited != 2 {
		t.Fatalf("got %d SBOM audit entries, want 2 (%v)", audited, err)
	}
}
