package main

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/cors"
)

func parseAllowedOrigins(configured string) ([]string, error) {
	var origins []string
	for value := range strings.SplitSeq(configured, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		origin, err := url.Parse(value)
		if err != nil || (origin.Scheme != "https" && origin.Scheme != "http") ||
			origin.Hostname() == "" || strings.Contains(origin.Host, "*") || origin.User != nil ||
			origin.RawQuery != "" || origin.ForceQuery || strings.Contains(value, "#") ||
			(origin.Path != "" && origin.Path != "/") {
			return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS must contain exact HTTP or HTTPS origins")
		}
		origins = append(origins, origin.Scheme+"://"+strings.ToLower(origin.Host))
	}
	return origins, nil
}

func corsPolicy(origins []string) func(http.Handler) http.Handler {
	if len(origins) == 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	return cors.Handler(cors.Options{
		AllowedOrigins: origins,
		AllowedMethods: []string{"GET", "HEAD", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type"},
		MaxAge:         300,
	})
}

func strictTransportSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}
