package integration

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/ai-devops/control-plane/internal/database"
)

func TestOrganizationAPIKeySecurity(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping PostgreSQL integration test in short mode")
	}
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	tenant := env.CreateTestTenant(t, "API Key Tenant")
	externalTenant := env.CreateTestTenant(t, "Other Tenant")
	org := env.CreateTestOrganization(t, tenant, "API Key Org")
	externalOrg := env.CreateTestOrganization(t, externalTenant, "External Org")
	admin := env.CreateTestUser(t, tenant, "key-admin", "key@example.test", "admin")
	other := env.CreateTestUser(t, externalTenant, "other-key-admin", "other@example.test", "admin")
	env.LoginUser(t, admin)
	env.LoginUser(t, other)

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	request := func(user *TestUser, method, path string, body any, want int) []byte {
		t.Helper()
		var encoded []byte
		if body != nil {
			var err error
			encoded, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		req, err := http.NewRequestWithContext(t.Context(), method, env.Server.URL+path, bytes.NewReader(encoded))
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
		response, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	const path = "/api/v1/api-keys"
	request(admin, http.MethodPost, path, map[string]any{"name": "expired", "organization_id": org, "expires_at": time.Now().Add(-time.Hour)}, http.StatusBadRequest)
	request(admin, http.MethodPost, path, map[string]string{"name": "unscoped"}, http.StatusBadRequest)
	request(admin, http.MethodPost, path, map[string]string{"name": "external", "organization_id": externalOrg}, http.StatusNotFound)
	defaultBody := request(admin, http.MethodPost, path, map[string]string{"name": "default lifetime", "organization_id": org}, http.StatusCreated)
	var automatic database.APIKey
	if err := json.Unmarshal(defaultBody, &automatic); err != nil || automatic.ExpiresAt == nil || automatic.ExpiresAt.Sub(automatic.CreatedAt) != 90*24*time.Hour {
		t.Fatal("expected a 90-day default lifetime")
	}
	var savedExpiry time.Time
	if err := env.DB.Pool.QueryRow(t.Context(), "SELECT expires_at FROM api_keys WHERE id=$1", automatic.ID).Scan(&savedExpiry); err != nil || !savedExpiry.Equal(*automatic.ExpiresAt) {
		t.Fatal("stored default expiry differs from response")
	}
	explicit := time.Now().UTC().Truncate(time.Microsecond).Add(time.Hour)
	body := request(admin, http.MethodPost, path,
		map[string]any{"name": "org test key", "organization_id": org, "expires_at": explicit}, http.StatusCreated)
	var issued database.APIKey
	if err := json.Unmarshal(body, &issued); err != nil || issued.ID == "" || issued.Key == "" {
		t.Fatal("creation response omitted the one-time key")
	}
	if issued.ExpiresAt == nil || !issued.ExpiresAt.Equal(explicit) {
		t.Fatal("explicit expiry changed")
	}
	var savedDigest []byte
	if err := env.DB.Pool.QueryRow(t.Context(), "SELECT key_hash FROM api_keys WHERE id = $1", issued.ID).Scan(&savedDigest); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(issued.Key))
	if !bytes.Equal(savedDigest, digest[:]) {
		t.Fatal("stored credential was not its digest")
	}

	list := request(admin, http.MethodGet, path, nil, http.StatusOK)
	if bytes.Contains(list, []byte(issued.Key)) || bytes.Contains(list, []byte(`"key":`)) {
		t.Fatal("key listing includes secret material")
	}
	if !bytes.Contains(list, []byte(issued.ID)) {
		t.Fatal("key metadata missing from own tenant listing")
	}
	if externalList := request(other, http.MethodGet, path, nil, http.StatusOK); bytes.Contains(externalList, []byte(issued.ID)) {
		t.Fatal("foreign tenant can list key")
	}
	request(other, http.MethodDelete, path+"/"+issued.ID, nil, http.StatusNotFound)
	request(admin, http.MethodDelete, path+"/"+issued.ID, nil, http.StatusNoContent)
}
