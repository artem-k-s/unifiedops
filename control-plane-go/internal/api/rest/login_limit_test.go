package rest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestLoginLimitAndRequestSize(t *testing.T) {
	router := chi.NewRouter()
	NewAPI(nil).RegisterRoutes(router)
	send := func(path, body, remoteAddr string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.RemoteAddr = remoteAddr
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	for i := 0; i < loginAttemptsPerMinute; i++ {
		if response := send("/login", "", "[2001:db8::1]:1234"); response.Code != http.StatusSeeOther {
			t.Fatalf("login attempt %d returned %d", i+1, response.Code)
		}
	}
	response := send("/login", "", "[2001:db8::1]:5678")
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "" {
		t.Fatalf("expected the same IP to share a limit across ports and receive Retry-After, got %d", response.Code)
	}
	spoofed := httptest.NewRequest(http.MethodPost, "/login", nil)
	spoofed.RemoteAddr = "[2001:db8::1]:5678"
	spoofed.Header.Set("X-Forwarded-For", "192.0.2.2")
	response = httptest.NewRecorder()
	router.ServeHTTP(response, spoofed)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("untrusted X-Forwarded-For bypassed the login limit, got %d", response.Code)
	}
	if response := send("/api/v1/auth/login", "", "[2001:db8::1]:5678"); response.Code != http.StatusGone {
		t.Fatalf("retired login route returned %d", response.Code)
	}
	response = send("/login", "username="+strings.Repeat("x", 16<<10), "192.0.2.1:1234")
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized login returned %d", response.Code)
	}
	if response := send("/login", "", "192.0.2.1:1234"); response.Code != http.StatusSeeOther {
		t.Fatalf("separate login client returned %d", response.Code)
	}
}

func TestLoginLimitResets(t *testing.T) {
	limiter := loginLimiter{clients: make(map[string]loginWindow)}
	now := time.Now()
	for i := 0; i < loginAttemptsPerMinute; i++ {
		if retry := limiter.retryAfter("192.0.2.1", now); retry != 0 {
			t.Fatalf("early limit at attempt %d", i+1)
		}
	}
	if retry := limiter.retryAfter("192.0.2.1", now.Add(time.Second)); retry != 59*time.Second {
		t.Fatalf("got retry time %s, want 59 seconds", retry)
	}
	if retry := limiter.retryAfter("192.0.2.1", now.Add(time.Minute)); retry != 0 {
		t.Fatalf("limit did not reset after one minute: %s", retry)
	}
}
