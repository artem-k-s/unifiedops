package integration

import (
	"net/http"
	"testing"
)

func TestSessionSecurity(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping PostgreSQL integration test in short mode")
	}
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	tenant := env.CreateTestTenant(t, "Session Tenant")
	user := env.CreateTestUser(t, tenant, "session-test", "session@example.test", "viewer")
	env.LoginUser(t, user)

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	request := func(method, path, origin, fetchSite string, want int) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, env.Server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "session_token", Value: user.SessionToken})
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if fetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", fetchSite)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		AssertHTTPStatus(t, resp, want)
	}

	request(http.MethodPost, "/login", "https://other.example.test", "cross-site", http.StatusForbidden)
	request(http.MethodPost, "/logout", "https://other.example.test", "", http.StatusForbidden)
	request(http.MethodPost, "/logout", "", "same-site", http.StatusForbidden)
	request(http.MethodGet, "/logout", "", "", http.StatusMethodNotAllowed)
	request(http.MethodGet, "/api/v1/stats", "", "", http.StatusOK)
	request(http.MethodPost, "/logout", env.Server.URL, "same-origin", http.StatusSeeOther)
	request(http.MethodGet, "/api/v1/stats", "", "", http.StatusSeeOther)

	env.LoginUser(t, user)
	if _, err := env.DB.Pool.Exec(t.Context(), "UPDATE users SET status = 'inactive' WHERE id = $1", user.ID); err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, "/api/v1/stats", "", "", http.StatusSeeOther)
}
