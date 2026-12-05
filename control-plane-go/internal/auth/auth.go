package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/ai-devops/control-plane/internal/database"
	"golang.org/x/crypto/bcrypt"
)

const (
	SessionCookieName = "session_token"
	SessionDuration   = 24 * time.Hour
)

// Role constants
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrSessionNotFound    = errors.New("session not found")
	ErrSessionExpired     = errors.New("session expired")
	ErrUnauthorized       = errors.New("unauthorized")
)

type AuthService struct {
	db *database.Database
}

func NewAuthService(db *database.Database) *AuthService {
	return &AuthService{db: db}
}

// Login authenticates user and creates a session
func (s *AuthService) Login(ctx context.Context, username, password, ipAddress, userAgent string) (*database.Session, *database.User, error) {
	// Get user by username
	user, err := s.db.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, nil, ErrInvalidCredentials
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, nil, ErrInvalidCredentials
	}

	// Check if user is active
	if user.Status != "active" {
		return nil, nil, errors.New("user account is not active")
	}

	// Generate session token
	sessionToken, err := generateSessionToken()
	if err != nil {
		return nil, nil, err
	}

	// Create session
	session := &database.Session{
		UserID:       user.ID,
		SessionToken: sessionToken,
		UserAgent:    &userAgent,
		ExpiresAt:    time.Now().Add(SessionDuration),
	}

	if ipAddress != "" {
		session.IPAddress = &ipAddress
	}

	if err := s.db.CreateSession(ctx, session); err != nil {
		return nil, nil, err
	}

	// Update last login
	if err := s.db.UpdateUserLastLogin(ctx, user.ID); err != nil {
		// Log but don't fail
	}

	return session, user, nil
}

// Logout invalidates a session
func (s *AuthService) Logout(ctx context.Context, sessionToken string) error {
	return s.db.DeleteSession(ctx, sessionToken)
}

// ValidateSession checks if session is valid and returns user
func (s *AuthService) ValidateSession(ctx context.Context, sessionToken string) (*database.User, error) {
	session, err := s.db.GetSessionByToken(ctx, sessionToken)
	if err != nil {
		return nil, ErrSessionNotFound
	}

	// Check if session expired
	if time.Now().After(session.ExpiresAt) {
		s.db.DeleteSession(ctx, sessionToken)
		return nil, ErrSessionExpired
	}

	// Get user
	user, err := s.db.GetUserByID(ctx, session.UserID)
	if err != nil {
		return nil, err
	}

	if user.Status != "active" {
		return nil, ErrUnauthorized
	}
	_ = s.db.UpdateSessionActivity(ctx, sessionToken)

	return user, nil
}

// HasPermission checks if user has required role
func HasPermission(userRole string, requiredRoles ...string) bool {
	// Admin has all permissions
	if userRole == RoleAdmin {
		return true
	}

	for _, role := range requiredRoles {
		if userRole == role {
			return true
		}
	}
	return false
}

// CanWrite checks if user can modify resources
func CanWrite(userRole string) bool {
	return HasPermission(userRole, RoleAdmin, RoleOperator)
}

// CanRead checks if user can view resources
func CanRead(userRole string) bool {
	return HasPermission(userRole, RoleAdmin, RoleOperator, RoleViewer)
}

// generateSessionToken generates a secure random session token
func generateSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// GetSessionFromRequest extracts session token from cookie
func GetSessionFromRequest(r *http.Request) string {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// SetSessionCookie sets session cookie in response
func SetSessionCookie(w http.ResponseWriter, r *http.Request, sessionToken string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    sessionToken,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie removes session cookie
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
}
