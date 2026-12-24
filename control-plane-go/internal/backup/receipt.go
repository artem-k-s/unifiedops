// Package backup reads the receipt that the existing pilot backup procedure
// writes after it has produced, decrypted and restored an archive into a
// throwaway PostgreSQL instance. It performs no backup operation itself and
// never reads key material.
//
// The receipt proves two things only: an archive was written at a known time,
// and that archive passed an automated restore into a fresh PostgreSQL. It does
// not prove that the deployment can be restored in place, nor that RPO/RTO were
// measured. Those stay separate acceptance items and are reported separately.
package backup

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// OverdueAfter matches pilot-backup.sh, which refuses a receipt older than
// 90000 seconds (25 hours).
const OverdueAfter = 25 * time.Hour

const maxReceiptBytes = 1024

var archivePattern = regexp.MustCompile(`^unifiedops-[0-9]{8}T[0-9]{6}Z-[a-zA-Z0-9]{8}\.pgdump\.gpg$`)

// Reason values explain why data is absent instead of reporting a healthy state.
const (
	ReasonNotConfigured = "not_configured"
	ReasonMissing       = "receipt_missing"
	ReasonUnreadable    = "receipt_unreadable"
	ReasonInvalid       = "receipt_invalid"
	ReasonClockSkew     = "clock_skew"
	ReasonArchiveAbsent = "archive_missing"
)

// Status is the reported state of the last backup. Every absent field is backed
// by a Reason so a caller never has to guess.
type Status struct {
	Configured bool `json:"configured"`
	Available  bool `json:"available"`
	// ReceiptPath is intentionally not serialised: the configured filesystem path
	// is deployment detail and must never reach an API client.
	ReceiptPath      string     `json:"-"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	AgeSeconds       *int64     `json:"age_seconds,omitempty"`
	Overdue          bool       `json:"overdue"`
	OverdueAfterSecs int64      `json:"overdue_after_seconds"`
	Archive          string     `json:"archive,omitempty"`
	ArchiveSizeBytes *int64     `json:"archive_size_bytes,omitempty"`
	// ArchivePresent only says the file named by the receipt exists right now.
	// It is not integrity verification.
	ArchivePresent bool `json:"archive_present"`
	// BackupVerifiedByProcedure is what the receipt actually proves: the backup
	// procedure decrypted this archive and restored it into a throwaway
	// PostgreSQL at the recorded time.
	BackupVerifiedByProcedure bool `json:"backup_verified_by_procedure"`
	// IntegrityVerifiedNow stays false: the Control Plane has no key material and
	// therefore cannot re-verify the archive. Presence or size are not proof.
	IntegrityVerifiedNow bool `json:"integrity_verified_now"`
	// FullRestoreVerified reports an operator-confirmed restore into a separate
	// recovery database. The backup procedure does not record one, so it stays
	// false until a separate acceptance document says otherwise.
	FullRestoreVerified bool   `json:"full_restore_verified"`
	Reason              string `json:"reason,omitempty"`
	Note                string `json:"note"`
}

const statusNote = "Backups cover the whole installation (one PostgreSQL domain database for all " +
	"organizations); there is no per-organization backup. A valid receipt proves the backup procedure " +
	"decrypted and restored the archive into a throwaway PostgreSQL at that time; it is not proof of the " +
	"archive's state right now. The Control Plane holds no key material, so current integrity is reported " +
	"as unverified, and a full restore into a recovery database with measured RPO/RTO is a separate " +
	"acceptance item."

// Read interprets the receipt file. archiveDir is optional: when empty the
// archive presence and size are not checked and IntegrityVerified stays false.
func Read(receiptPath, archiveDir string) Status {
	status := Status{
		ReceiptPath:      receiptPath,
		OverdueAfterSecs: int64(OverdueAfter.Seconds()),
		Note:             statusNote,
	}
	if strings.TrimSpace(receiptPath) == "" {
		status.Reason = ReasonNotConfigured
		return status
	}
	status.Configured = true
	raw, err := readBounded(receiptPath)
	if err != nil {
		switch {
		case errors.Is(err, os.ErrNotExist):
			status.Reason = ReasonMissing
		case errors.Is(err, errNotRegular):
			// A symlink or device would let the configured path resolve outside the
			// operator-controlled directory, so it is refused rather than followed.
			status.Reason = ReasonUnreadable
		default:
			status.Reason = ReasonUnreadable
		}
		return status
	}
	stamp, name, ok := parse(string(raw))
	if !ok {
		status.Reason = ReasonInvalid
		return status
	}
	completed := time.Unix(stamp, 0).UTC()
	age := time.Since(completed)
	if age < 0 {
		// A timestamp in the future means clock skew, not a fresh backup.
		status.Reason = ReasonClockSkew
		status.CompletedAt = &completed
		return status
	}
	seconds := int64(age.Seconds())
	status.Available = true
	status.CompletedAt = &completed
	status.AgeSeconds = &seconds
	status.Archive = name
	status.Overdue = age > OverdueAfter
	// A valid receipt is the procedure's own record that it verified this archive
	// when it was written. That is a historical fact, not a statement about now.
	status.BackupVerifiedByProcedure = true
	status.IntegrityVerifiedNow = false

	if archiveDir != "" {
		archiveInfo, err := os.Lstat(filepath.Join(archiveDir, name))
		if err != nil || !archiveInfo.Mode().IsRegular() {
			status.Available = false
			status.Reason = ReasonArchiveAbsent
			// Nothing here is current any more: a missing archive must not also
			// report an age-based alarm, or consumers see available=false with
			// overdue=true and cannot tell what to act on.
			status.Overdue = false
			return status
		}
		size := archiveInfo.Size()
		status.ArchiveSizeBytes = &size
		// Existence and size are all the Control Plane can observe without keys;
		// they are reported as presence, never as a fresh integrity check.
		status.ArchivePresent = true
	}
	return status
}

var errNotRegular = errors.New("backup: not a regular file")

// readBounded reads a small regular file without following a symlink or a device
// node that the configured path could point at. The size is bounded twice: from
// Lstat before opening and from the opened descriptor, so a file that grows
// between the two cannot be read past the limit.
func readBounded(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	if info.Size() > maxReceiptBytes {
		return nil, errNotRegular
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	// Lstat then Open is not atomic: the path can be swapped for a symlink in
	// between, and fstat would then describe the target. Requiring the descriptor
	// to be the same file that Lstat saw closes that window.
	if !os.SameFile(info, opened) {
		return nil, errNotRegular
	}
	if !opened.Mode().IsRegular() || opened.Size() > maxReceiptBytes {
		return nil, errNotRegular
	}
	// The file can still grow between Stat and the read, so the limit is enforced
	// on the bytes actually returned rather than only on the size metadata.
	raw, err := io.ReadAll(io.LimitReader(file, maxReceiptBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxReceiptBytes {
		return nil, errNotRegular
	}
	return raw, nil
}

// parse reads exactly "<epoch-seconds> <archive-name>" and rejects anything else,
// including a name that could escape the archive directory.
func parse(raw string) (int64, string, bool) {
	fields := strings.Fields(raw)
	if len(fields) != 2 {
		return 0, "", false
	}
	stamp, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || stamp <= 0 || len(fields[0]) != 10 {
		return 0, "", false
	}
	if !archivePattern.MatchString(fields[1]) {
		return 0, "", false
	}
	return stamp, fields[1], true
}
