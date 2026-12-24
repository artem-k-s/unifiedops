package backup

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const archiveName = "unifiedops-20260101T030405Z-abcdef12.pgdump.gpg"

func writeReceipt(t *testing.T, content string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "last-backup")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	archives := filepath.Join(dir, "copies")
	if err := os.Mkdir(archives, 0700); err != nil {
		t.Fatal(err)
	}
	return path, archives
}

func stampOf(unix int64) string { return strconv.FormatInt(unix, 10) }

func TestReadFreshBackup(t *testing.T) {
	path, archives := writeReceipt(t, stampOf(time.Now().Add(-time.Hour).Unix())+" "+archiveName+"\n")
	if err := os.WriteFile(filepath.Join(archives, archiveName), make([]byte, 2048), 0600); err != nil {
		t.Fatal(err)
	}
	status := Read(path, archives)
	if !status.Configured || !status.Available || status.Overdue {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.Archive != archiveName || status.ArchiveSizeBytes == nil || *status.ArchiveSizeBytes != 2048 {
		t.Fatalf("archive not reported: %+v", status)
	}
	if !status.BackupVerifiedByProcedure || !status.ArchivePresent {
		t.Fatalf("receipt or archive presence not reported: %+v", status)
	}
	// Presence is not a fresh integrity check: the Control Plane holds no keys.
	if status.IntegrityVerifiedNow {
		t.Fatal("current integrity must not be claimed without key material")
	}
	// A verified archive is not a verified site restore.
	if status.FullRestoreVerified {
		t.Fatal("full restore must not be inferred from the backup receipt")
	}
	if status.AgeSeconds == nil || *status.AgeSeconds < 3500 || *status.AgeSeconds > 3700 {
		t.Fatalf("age not reported: %+v", status.AgeSeconds)
	}
	if status.CompletedAt == nil || status.CompletedAt.Location() != time.UTC {
		t.Fatalf("completion time not reported in UTC: %+v", status.CompletedAt)
	}
}

func TestReadOverdueBackup(t *testing.T) {
	path, archives := writeReceipt(t, stampOf(time.Now().Add(-26*time.Hour).Unix())+" "+archiveName+"\n")
	if err := os.WriteFile(filepath.Join(archives, archiveName), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	status := Read(path, archives)
	if !status.Available || !status.Overdue {
		t.Fatalf("overdue backup not flagged: %+v", status)
	}
	if status.OverdueAfterSecs != 90000 {
		t.Fatalf("overdue threshold changed: %d", status.OverdueAfterSecs)
	}
}

func TestReadAbsentOrBrokenReceipt(t *testing.T) {
	dir := t.TempDir()
	// Not configured is different from missing: neither may look healthy.
	if status := Read("", ""); status.Configured || status.Available || status.Reason != ReasonNotConfigured {
		t.Fatalf("not configured: %+v", status)
	}
	if status := Read(filepath.Join(dir, "missing"), ""); !status.Configured || status.Available || status.Reason != ReasonMissing {
		t.Fatalf("missing receipt: %+v", status)
	}
	invalid := []string{
		"",
		"not-a-receipt",
		"1700000000",
		"1700000000 ../escape.pgdump.gpg",
		"1700000000 unifiedops-20260101T030405Z-abcdef12.pgdump.gpg extra",
		"80000000 unifiedops-20260101T030405Z-abcdef12.pgdump.gpg",
		"1700000000 unifiedops-evil.pgdump.gpg",
	}
	for _, content := range invalid {
		path, _ := writeReceipt(t, content)
		if status := Read(path, ""); status.Available || status.Reason != ReasonInvalid {
			t.Fatalf("accepted invalid receipt %q: %+v", content, status)
		}
	}
}

func TestReadArchiveGoneOrClockSkew(t *testing.T) {
	path, archives := writeReceipt(t, stampOf(time.Now().Add(-time.Hour).Unix())+" "+archiveName)
	status := Read(path, archives)
	if status.Available || status.Reason != ReasonArchiveAbsent {
		t.Fatalf("missing archive accepted: %+v", status)
	}
	if status.Overdue {
		t.Fatalf("missing archive must not also report overdue: %+v", status)
	}
	if status.ArchivePresent || status.IntegrityVerifiedNow {
		t.Fatal("archive claimed present or verified without a file")
	}

	skewPath, _ := writeReceipt(t, stampOf(time.Now().Add(2*time.Hour).Unix())+" "+archiveName)
	skew := Read(skewPath, "")
	if skew.Available || skew.Reason != ReasonClockSkew {
		t.Fatalf("future timestamp accepted: %+v", skew)
	}
}

func TestReadRejectsSymlinkedReceipt(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere")
	stamp := stampOf(time.Now().Add(-time.Hour).Unix())
	if err := os.WriteFile(target, []byte(stamp+" "+archiveName+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "last-backup")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if status := Read(link, ""); status.Available || status.Reason != ReasonUnreadable {
		t.Fatalf("symlinked receipt accepted: %+v", status)
	}
}

func TestReadRejectsOversizedReceipt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "last-backup")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", maxReceiptBytes+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if status := Read(path, ""); status.Available || status.Reason != ReasonUnreadable {
		t.Fatalf("oversized receipt accepted: %+v", status)
	}
}
