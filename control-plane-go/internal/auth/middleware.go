package auth

import (
	"context"
	"net/http"

	"github.com/ai-devops/control-plane/internal/database"
)

type contextKey string

const (
	userContextKey contextKey = "user"
)

// AuthMiddleware validates session and adds user to context
func (s *AuthService) AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sessionToken := GetSessionFromRequest(r)
		if sessionToken == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		user, err := s.ValidateSession(r.Context(), sessionToken)
		if err != nil {
			ClearSessionCookie(w, r)
			http.Redirect(w, r, "/login?error=session_expired", http.StatusSeeOther)
			return
		}

		w.Header().Set("Cache-Control", "no-store")

		// Add user to context
		ctx := context.WithValue(r.Context(), userContextKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireRole middleware checks if user has required role
func (s *AuthService) RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := GetUserFromContext(r.Context())
			if user == nil {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			if !HasPermission(user.Role, roles...) {
				http.Error(w, "Forbidden: insufficient permissions", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RequireAdmin middleware - only admin can access
func (s *AuthService) RequireAdmin(next http.Handler) http.Handler {
	return s.RequireRole(RoleAdmin)(next)
}

// RequireWrite middleware - admin or operator can access
func (s *AuthService) RequireWrite(next http.Handler) http.Handler {
	return s.RequireRole(RoleAdmin, RoleOperator)(next)
}

// GetUserFromContext extracts user from context
func GetUserFromContext(ctx context.Context) *database.User {
	user, ok := ctx.Value(userContextKey).(*database.User)
	if !ok {
		return nil
	}
	return user
}
