package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// LoginUser performs login and returns session token
func (env *TestEnvironment) LoginUser(t *testing.T, user *TestUser) string {
	t.Helper()

	ctx := context.Background()

	// Get user from DB
	dbUser, err := env.DB.GetUserByUsername(ctx, user.Username)
	if err != nil {
		t.Fatalf("Failed to get user: %v", err)
	}

	// Create session
	sessionID := uuid.New().String()
	sessionToken := uuid.New().String()
	
	query := `
		INSERT INTO sessions (id, user_id, session_token, created_at, expires_at)
		VALUES ($1, $2, $3, NOW(), NOW() + INTERVAL '24 hours')
	`
	_, err = env.DB.Pool.Exec(ctx, query, sessionID, dbUser.ID, sessionToken)
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	user.SessionToken = sessionToken
	return sessionToken
}

// MakeAuthenticatedRequest makes HTTP request with session cookie
func (env *TestEnvironment) MakeAuthenticatedRequest(t *testing.T, method, path string, user *TestUser) *http.Response {
	t.Helper()

	url := env.Server.URL + path
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}

	// Add session cookie
	if user.SessionToken != "" {
		req.AddCookie(&http.Cookie{
			Name:  "session_token",
			Value: user.SessionToken,
		})
	}

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // Don't follow redirects
		},
	}
	
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Failed to make request: %v", err)
	}

	return resp
}

// AssertHTTPStatus asserts HTTP status code
func AssertHTTPStatus(t *testing.T, resp *http.Response, expected int) {
	t.Helper()
	if resp.StatusCode != expected {
		t.Errorf("Expected status %d, got %d", expected, resp.StatusCode)
	}
}

// AssertContains asserts that haystack contains needle
func AssertContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if !contains(haystack, needle) {
		t.Errorf("Expected to contain %q, but didn't", needle)
	}
}

// AssertNotContains asserts that haystack does not contain needle
func AssertNotContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if contains(haystack, needle) {
		t.Errorf("Expected to NOT contain %q, but did", needle)
	}
}

// contains checks if string contains substring
func contains(s, substr string) bool {
	if len(substr) == 0 {
		return true
	}
	if len(s) < len(substr) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
