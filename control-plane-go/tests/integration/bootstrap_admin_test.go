package integration

import (
	"errors"
	"strings"
	"testing"

	"github.com/ai-devops/control-plane/internal/database"
	"golang.org/x/crypto/bcrypt"
)

func TestBootstrapFirstAdministrator(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping PostgreSQL integration test in short mode")
	}
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	tenant := env.CreateTestTenant(t, "Bootstrap Tenant")
	otherTenant := env.CreateTestTenant(t, "Other Bootstrap Tenant")
	password := strings.Repeat("fixture", 3)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := env.DB.BootstrapAdmin(ctx, tenant, "bootstrap", "bootstrap@example.test", string(hash)); err != nil {
		t.Fatal(err)
	}
	session, user, err := env.AuthService.Login(ctx, "bootstrap", password, "", "test")
	if err != nil || session == nil || user.TenantID != tenant || user.Role != "admin" {
		t.Fatalf("bootstrapped user could not log in as administrator: %v", err)
	}
	err = env.DB.BootstrapAdmin(ctx, tenant, "second-admin", "second@example.test", string(hash))
	if !errors.Is(err, database.ErrTenantAlreadyHasAdmin) {
		t.Fatalf("invalid result for second bootstrap: %v", err)
	}
	err = env.DB.BootstrapAdmin(ctx, otherTenant, "bootstrap", "other@example.test", string(hash))
	if !errors.Is(err, database.ErrBootstrapUsernameUsed) {
		t.Fatalf("invalid result for reused username: %v", err)
	}
	var audited int
	err = env.DB.Pool.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE tenant_id = $1 AND action = 'bootstrap_admin'", tenant).Scan(&audited)
	if err != nil || audited != 1 {
		t.Fatalf("got %d audit entries, want 1 (%v)", audited, err)
	}
}
