package integration

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/ai-devops/control-plane/internal/api/rest"
	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// TestEnvironment holds test environment state
type TestEnvironment struct {
	DB          *database.Database
	AuthService *auth.AuthService
	API         *rest.API
	Server      *httptest.Server
}

// TestUser represents a test user with credentials
type TestUser struct {
	ID             string
	Username       string
	Password       string
	Email          string
	Role           string
	TenantID       string
	OrganizationID string
	SessionToken   string
}

// SetupTestEnvironment creates a test environment with DB and HTTP server
func SetupTestEnvironment(t *testing.T) *TestEnvironment {
	t.Helper()

	// Get test database URL
	dbURL := getTestDatabaseURL()
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	// Connect to database
	db, err := database.NewDatabase(dbURL)
	if err != nil {
		t.Fatalf("Failed to connect to test database: %v", err)
	}

	// Create auth service
	authService := auth.NewAuthService(db)

	// Create REST API
	api := rest.NewAPI(db)

	// Create router and register routes
	r := chi.NewRouter()
	api.RegisterRoutes(r)

	// Create test HTTP server
	server := httptest.NewServer(r)

	return &TestEnvironment{
		DB:          db,
		AuthService: authService,
		API:         api,
		Server:      server,
	}
}

// Cleanup cleans up test environment
func (env *TestEnvironment) Cleanup(t *testing.T) {
	t.Helper()

	// Close server
	if env.Server != nil {
		env.Server.Close()
	}

	// Clean up database
	ctx := context.Background()
	tables := []string{
		"sessions",
		"user_organizations",
		"api_keys",
		"agent_commands",
		"agents",
		"services",
		"users",
		"organizations",
		"tenants",
	}

	for _, table := range tables {
		_, err := env.DB.Pool.Exec(ctx, "DELETE FROM "+table+" WHERE true")
		if err != nil {
			t.Logf("Warning: Failed to clean up table %s: %v", table, err)
		}
	}

	// Close database connection
	if env.DB != nil {
		env.DB.Close()
	}
}

// CreateTestTenant creates a test tenant
func (env *TestEnvironment) CreateTestTenant(t *testing.T, name string) string {
	t.Helper()

	ctx := context.Background()
	tenantID := uuid.New()
	slug := "test-tenant-" + tenantID.String()[:8]

	query := `
		INSERT INTO tenants (id, name, slug, status, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW())
	`
	_, err := env.DB.Pool.Exec(ctx, query, tenantID, name, slug)
	if err != nil {
		t.Fatalf("Failed to create test tenant: %v", err)
	}

	return tenantID.String()
}

// CreateTestOrganization creates a test organization
func (env *TestEnvironment) CreateTestOrganization(t *testing.T, tenantID, name string) string {
	t.Helper()

	ctx := context.Background()
	orgID := uuid.New()
	slug := "test-org-" + orgID.String()[:8]

	query := `
		INSERT INTO organizations (id, tenant_id, name, slug, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'active', NOW(), NOW())
	`
	_, err := env.DB.Pool.Exec(ctx, query, orgID, tenantID, name, slug)
	if err != nil {
		t.Fatalf("Failed to create test organization: %v", err)
	}

	return orgID.String()
}

// CreateTestUser creates a test user and returns TestUser with credentials
func (env *TestEnvironment) CreateTestUser(t *testing.T, tenantID, username, email, role string) *TestUser {
	t.Helper()

	ctx := context.Background()
	userID := uuid.New()
	password := "testpassword123"

	// Hash password using bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	query := `
		INSERT INTO users (id, tenant_id, username, email, password_hash, role, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', NOW(), NOW())
	`
	_, err = env.DB.Pool.Exec(ctx, query, userID, tenantID, username, email, string(hashedPassword), role)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	return &TestUser{
		ID:       userID.String(),
		Username: username,
		Password: password,
		Email:    email,
		Role:     role,
		TenantID: tenantID,
	}
}

// AddUserToOrganization adds user to organization with role
func (env *TestEnvironment) AddUserToOrganization(t *testing.T, userID, orgID, role string) {
	t.Helper()

	ctx := context.Background()
	query := `
		INSERT INTO user_organizations (user_id, organization_id, role, created_at)
		VALUES ($1, $2, $3, NOW())
	`
	_, err := env.DB.Pool.Exec(ctx, query, userID, orgID, role)
	if err != nil {
		t.Fatalf("Failed to add user to organization: %v", err)
	}
}


// CreateTestAgent creates a test agent in database
func (env *TestEnvironment) CreateTestAgent(t *testing.T, tenantID, orgID, hostname string) string {
	t.Helper()

	ctx := context.Background()
	agentID := uuid.New()

	query := `
		INSERT INTO agents (id, tenant_id, organization_id, hostname, platform, status, created_at, updated_at, last_heartbeat)
		VALUES ($1, $2, $3, $4, 'linux', 'online', NOW(), NOW(), NOW())
	`
	_, err := env.DB.Pool.Exec(ctx, query, agentID, tenantID, orgID, hostname)
	if err != nil {
		t.Fatalf("Failed to create test agent: %v", err)
	}

	return agentID.String()
}

// getTestDatabaseURL returns test database URL
func getTestDatabaseURL() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	// Используем отдельную тестовую БД на порту 5434
	return "postgresql://aidevops:aidevops_pass_123@localhost:5434/aidevops_test"
}

