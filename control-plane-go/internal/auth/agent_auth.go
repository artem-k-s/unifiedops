package auth

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
)

const (
	AgentAPIKeyHeader = "X-Agent-API-Key"
)

// AgentAuthMiddleware validates agent API key from header
func (s *AuthService) AgentAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKey := r.Header.Get(AgentAPIKeyHeader)
		
		if apiKey == "" {
			// Try Authorization header: "Bearer <token>"
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				apiKey = strings.TrimPrefix(authHeader, "Bearer ")
			}
		}
		
		if apiKey == "" {
			http.Error(w, "unauthorized: missing API key", http.StatusUnauthorized)
			return
		}

		// Validate API key
		if err := s.ValidateAgentAPIKey(r.Context(), apiKey); err != nil {
			http.Error(w, "unauthorized: invalid API key", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// ValidateAgentAPIKey validates agent API key and updates last_used_at
func (s *AuthService) ValidateAgentAPIKey(ctx context.Context, apiKey string) error {
	// Get valid API keys from database
	validKeys, err := s.db.GetActiveAPIKeys(ctx)
	if err != nil {
		return err
	}

	// Constant-time comparison to prevent timing attacks
	for _, validKey := range validKeys {
		if subtle.ConstantTimeCompare([]byte(apiKey), []byte(validKey.Key)) == 1 {
			// Update last_used_at timestamp (async, ignore errors)
			go s.db.UpdateAPIKeyLastUsed(context.Background(), validKey.ID)
			return nil
		}
	}

	return ErrInvalidCredentials
}