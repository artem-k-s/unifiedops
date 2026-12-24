package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type backupReportResponse struct {
	Backup struct {
		Configured       bool       `json:"configured"`
		Available        bool       `json:"available"`
		CompletedAt      *time.Time `json:"completed_at"`
		AgeSeconds       *int64     `json:"age_seconds"`
		Overdue          bool       `json:"overdue"`
		OverdueAfterSecs int64      `json:"overdue_after_seconds"`
		Archive          string     `json:"archive"`
		ArchiveSizeBytes *int64     `json:"archive_size_bytes"`
		ArchivePresent   bool       `json:"archive_present"`
		BackupVerifyProc bool       `json:"backup_verified_by_procedure"`
		IntegrityNow     bool       `json:"integrity_verified_now"`
		FullRestore      bool       `json:"full_restore_verified"`
		Reason           string     `json:"reason"`
		Note             string     `json:"note"`
	} `json:"backup"`
	Scope struct {
		InstallationWide bool     `json:"installation_wide"`
		PerOrganization  bool     `json:"per_organization"`
		Covered          []string `json:"covered"`
		NotCovered       []string `json:"not_covered"`
	} `json:"scope"`
}

const backupArchiveName = "unifiedops-20260101T030405Z-abcdef12.pgdump.gpg"

func (env *TestEnvironment) readBackupReport(t *testing.T, user *TestUser) (int, backupReportResponse) {
	t.Helper()
	resp := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/reports/backup", user)
	defer resp.Body.Close()
	var report backupReportResponse
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
			t.Fatalf("decode backup report: %v", err)
		}
	}
	return resp.StatusCode, report
}

// TestBackupReportStates covers the four states a manager must be able to tell
// apart: not configured, receipt missing, verified and current, verified but
// overdue. None of them may look healthy when data is absent.
//
// Access is admin-only on purpose: one backup protects the whole installation, so
// the report describes platform state that a tenant viewer must not see.
func TestBackupReportStates(t *testing.T) {
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	tenant := env.CreateTestTenant(t, "Backup Tenant")
	viewer := env.CreateTestUser(t, tenant, "backup-viewer", "backup-viewer@example.test", "viewer")
	operator := env.CreateTestUser(t, tenant, "backup-operator", "backup-operator@example.test", "operator")
	admin := env.CreateTestUser(t, tenant, "backup-admin", "backup-admin@example.test", "admin")
	env.LoginUser(t, viewer)
	env.LoginUser(t, operator)
	env.LoginUser(t, admin)

	dir := t.TempDir()
	archives := filepath.Join(dir, "copies")
	if err := os.Mkdir(archives, 0700); err != nil {
		t.Fatal(err)
	}
	receipt := filepath.Join(dir, "last-backup")

	// 0. Only a global administrator may read installation-wide backup state.
	// "admin" means the global users.role, not the organization role: a user whose
	// only elevated role is organization administrator must still be refused.
	t.Setenv("UNIFIEDOPS_BACKUP_RECEIPT_FILE", receipt)
	t.Setenv("UNIFIEDOPS_BACKUP_ARCHIVE_DIR", archives)
	orgAdmin := env.CreateTestUser(t, tenant, "backup-org-admin", "backup-org-admin@example.test", "viewer")
	org := env.CreateTestOrganization(t, tenant, "Backup Org")
	env.AddUserToOrganization(t, orgAdmin.ID, org, "org_admin")
	env.LoginUser(t, orgAdmin)
	// An organization-level super_admin is still not the deployment administrator:
	// the guard reads users.role only and must ignore user_organizations entirely.
	orgSuper := env.CreateTestUser(t, tenant, "backup-org-super", "backup-org-super@example.test", "viewer")
	env.AddUserToOrganization(t, orgSuper.ID, org, "super_admin")
	env.LoginUser(t, orgSuper)
	for _, denied := range []*TestUser{viewer, operator, orgAdmin, orgSuper} {
		if status, _ := env.readBackupReport(t, denied); status != http.StatusForbidden {
			t.Fatalf("%s read backup state, status %d", denied.Username, status)
		}
		// The HTML page is the same surface and must be closed by the same guard.
		page := env.MakeAuthenticatedRequest(t, http.MethodGet, "/reports/backup", denied)
		page.Body.Close()
		if page.StatusCode != http.StatusForbidden {
			t.Fatalf("%s opened the backup page, status %d", denied.Username, page.StatusCode)
		}
	}

	// 1. Not configured: the report must say so instead of showing a healthy zero.
	t.Setenv("UNIFIEDOPS_BACKUP_RECEIPT_FILE", "")
	t.Setenv("UNIFIEDOPS_BACKUP_ARCHIVE_DIR", "")
	status, notConfigured := env.readBackupReport(t, admin)
	if status != http.StatusOK {
		t.Fatalf("not configured status %d", status)
	}
	if notConfigured.Backup.Configured || notConfigured.Backup.Available || notConfigured.Backup.Reason != "not_configured" {
		t.Fatalf("not configured: %+v", notConfigured.Backup)
	}

	// 2. Configured but the receipt is absent.
	t.Setenv("UNIFIEDOPS_BACKUP_RECEIPT_FILE", receipt)
	t.Setenv("UNIFIEDOPS_BACKUP_ARCHIVE_DIR", archives)
	status, missing := env.readBackupReport(t, admin)
	if status != http.StatusOK || missing.Backup.Available || missing.Backup.Reason != "receipt_missing" {
		t.Fatalf("missing receipt: status %d, %+v", status, missing.Backup)
	}

	// 3. A current, verified archive.
	if err := os.WriteFile(filepath.Join(archives, backupArchiveName), make([]byte, 4096), 0600); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().Add(-2 * time.Hour).Unix()
	if err := os.WriteFile(receipt, []byte(itoa(stamp)+" "+backupArchiveName+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	status, current := env.readBackupReport(t, admin)
	if status != http.StatusOK {
		t.Fatalf("current status %d", status)
	}
	if !current.Backup.Configured || !current.Backup.Available || current.Backup.Overdue {
		t.Fatalf("current backup: %+v", current.Backup)
	}
	if !current.Backup.BackupVerifyProc || !current.Backup.ArchivePresent {
		t.Fatalf("receipt or archive presence not reported: %+v", current.Backup)
	}
	// Archive presence must never be presented as a current integrity check.
	if current.Backup.IntegrityNow {
		t.Fatal("current integrity claimed without key material")
	}
	// A verified archive must never be presented as a verified site restore.
	if current.Backup.FullRestore {
		t.Fatal("full restore inferred from the backup receipt")
	}
	if current.Backup.ArchiveSizeBytes == nil || *current.Backup.ArchiveSizeBytes != 4096 {
		t.Fatalf("archive size: %+v", current.Backup.ArchiveSizeBytes)
	}
	if current.Backup.OverdueAfterSecs != 90000 {
		t.Fatalf("overdue threshold: %d", current.Backup.OverdueAfterSecs)
	}
	if !current.Scope.InstallationWide || current.Scope.PerOrganization {
		t.Fatalf("scope: %+v", current.Scope)
	}
	if len(current.Scope.Covered) == 0 || len(current.Scope.NotCovered) == 0 {
		t.Fatalf("coverage lists missing: %+v", current.Scope)
	}

	// 4. The archive named by the receipt disappears: no longer proof of anything.
	if err := os.Remove(filepath.Join(archives, backupArchiveName)); err != nil {
		t.Fatal(err)
	}
	status, gone := env.readBackupReport(t, admin)
	if status != http.StatusOK || gone.Backup.Available || gone.Backup.Reason != "archive_missing" {
		t.Fatalf("missing archive: status %d, %+v", status, gone.Backup)
	}
	if gone.Backup.Overdue {
		t.Fatalf("missing archive reported as overdue as well: %+v", gone.Backup)
	}
	if gone.Backup.ArchivePresent {
		t.Fatal("archive claimed present after removal")
	}

	// A stale receipt is reported as overdue, not as current.
	if err := os.WriteFile(filepath.Join(archives, backupArchiveName), make([]byte, 16), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * time.Hour).Unix()
	if err := os.WriteFile(receipt, []byte(itoa(old)+" "+backupArchiveName+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	status, overdue := env.readBackupReport(t, admin)
	if status != http.StatusOK || !overdue.Backup.Available || !overdue.Backup.Overdue {
		t.Fatalf("overdue backup: status %d, %+v", status, overdue.Backup)
	}

	// Anonymous callers get no installation state.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	anonymous, err := client.Get(env.Server.URL + "/api/v1/reports/backup")
	if err != nil {
		t.Fatal(err)
	}
	defer anonymous.Body.Close()
	if anonymous.StatusCode != http.StatusUnauthorized && anonymous.StatusCode != http.StatusSeeOther {
		t.Fatalf("anonymous status %d, want 401 or a login redirect", anonymous.StatusCode)
	}

	// The configured filesystem path must never be serialised into the response.
	raw := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/reports/backup", admin)
	defer raw.Body.Close()
	body, err := io.ReadAll(raw.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"receipt_path", receipt, archives} {
		if strings.Contains(string(body), forbidden) {
			t.Fatalf("response leaked %q", forbidden)
		}
	}
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
