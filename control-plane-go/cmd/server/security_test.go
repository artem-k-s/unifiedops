package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestProductionConfigurationRequiresTLSAndMTLS(t *testing.T) {
	t.Setenv("PRODUCTION", "true")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("ENABLE_TLS", "false")
	t.Setenv("ENABLE_MTLS", "true")
	if _, err := loadConfig(); err == nil {
		t.Fatal("production accepted without TLS")
	}
	t.Setenv("ENABLE_TLS", "true")
	t.Setenv("ENABLE_MTLS", "false")
	if _, err := loadConfig(); err == nil {
		t.Fatal("production accepted without mTLS")
	}
	t.Setenv("ENABLE_MTLS", "true")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://console.example.test/, http://localhost:3000")
	config, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !config.Production || !slices.Equal(config.AllowedOrigins, []string{"https://console.example.test", "http://localhost:3000"}) {
		t.Fatalf("unexpected production configuration: %+v", config)
	}
	t.Setenv("PRODUCTION", "typo")
	if _, err := loadConfig(); err == nil {
		t.Fatal("accepted invalid PRODUCTION value")
	}
}

func TestCORSRequiresExplicitOrigin(t *testing.T) {
	for _, invalid := range []string{"*", "https://*.example.test", "https://example.test/other", "https://user@example.test", "file://example.test"} {
		if _, err := parseAllowedOrigins(invalid); err == nil {
			t.Errorf("accepted invalid origin %q", invalid)
		}
	}
	origin := "https://console.example.test"
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for _, tc := range []struct {
		allow []string
		from  string
		want  string
	}{
		{nil, origin, ""},
		{[]string{origin}, origin, origin},
		{[]string{origin}, "https://other.example.test", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "https://control-plane.example.test/health", nil)
		req.Header.Set("Origin", tc.from)
		response := httptest.NewRecorder()
		corsPolicy(tc.allow)(ok).ServeHTTP(response, req)
		if got := response.Header().Get("Access-Control-Allow-Origin"); got != tc.want {
			t.Errorf("got origin %q for %q, want %q", got, tc.from, tc.want)
		}
	}
}

func TestStrictTransportSecurityUsesTLS(t *testing.T) {
	handler := strictTransportSecurity(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for url, want := range map[string]string{
		"https://example.test/health": "max-age=31536000",
		"http://example.test/health":  "",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, url, nil))
		if got := response.Header().Get("Strict-Transport-Security"); got != want {
			t.Errorf("got HSTS %q for %s, want %q", got, url, want)
		}
	}
}
