package executor

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
)

const (
	serviceRestartDomain = "unifiedops/service-job/v1\x00"
	maxJobLifetime       = 5 * time.Minute
	maxRestartDuration   = 45 * time.Second
	maxServiceJobBytes   = 4096
)

var systemdServiceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:@-]{0,246}\.service$`)

type ServiceRestartJob struct {
	Version        int       `json:"version"`
	Operation      string    `json:"operation"`
	ID             uuid.UUID `json:"id"`
	TenantID       uuid.UUID `json:"tenant_id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	AgentID        uuid.UUID `json:"agent_id"`
	AgentKeySHA256 string    `json:"agent_key_sha256"`
	Unit           string    `json:"unit"`
	RequestedBy    uuid.UUID `json:"requested_by"`
	ApprovedBy     uuid.UUID `json:"approved_by"`
	ApprovedAt     time.Time `json:"approved_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type ServiceRestartConfig struct {
	TenantID, OrganizationID, AgentID uuid.UUID
	AgentKeySHA256                    string
	SigningKey                        ed25519.PublicKey
	AllowedUnits                      []string
	ReplayDirectory                   string
}

type ServiceRestarter struct {
	config ServiceRestartConfig
	units  map[string]struct{}
	now    func() time.Time
	run    func(context.Context, ...string) error
}

func NewServiceRestarter(config ServiceRestartConfig) (*ServiceRestarter, error) {
	fingerprint, err := hex.DecodeString(config.AgentKeySHA256)
	if config.TenantID == uuid.Nil || config.OrganizationID == uuid.Nil || config.AgentID == uuid.Nil ||
		err != nil || len(fingerprint) != 32 || config.AgentKeySHA256 != hex.EncodeToString(fingerprint) ||
		len(config.SigningKey) != ed25519.PublicKeySize || !filepath.IsAbs(config.ReplayDirectory) ||
		len(config.AllowedUnits) == 0 {
		return nil, errors.New("invalid or disabled service restart configuration")
	}
	units := make(map[string]struct{}, len(config.AllowedUnits))
	for _, name := range config.AllowedUnits {
		if !systemdServiceName.MatchString(name) || strings.Contains(name, "@.") {
			return nil, fmt.Errorf("invalid allowlisted systemd unit %q", name)
		}
		units[name] = struct{}{}
	}
	if err := checkReplayDirectory(config.ReplayDirectory); err != nil {
		return nil, err
	}
	config.SigningKey = bytes.Clone(config.SigningKey)
	return &ServiceRestarter{
		config: config, units: units, now: time.Now,
		run: func(ctx context.Context, args ...string) error {
			return exec.CommandContext(ctx, "/usr/bin/systemctl", args...).Run()
		},
	}, nil
}

// Restart validates and consumes one signed job before calling systemd.
func (r *ServiceRestarter) Restart(ctx context.Context, payload, signature []byte) error {
	_, err := r.RestartWithJobID(ctx, payload, signature)
	return err
}

// RestartWithJobID returns a reportable ID only after validating signature and scope.
func (r *ServiceRestarter) RestartWithJobID(ctx context.Context, payload, signature []byte) (uuid.UUID, error) {
	if r == nil || len(r.config.SigningKey) != ed25519.PublicKeySize || len(payload) == 0 || len(payload) > maxServiceJobBytes ||
		!ed25519.Verify(r.config.SigningKey, append([]byte(serviceRestartDomain), payload...), signature) {
		return uuid.Nil, errors.New("service restart job signature rejected")
	}
	var job ServiceRestartJob
	if err := json.Unmarshal(payload, &job); err != nil {
		return uuid.Nil, errors.New("invalid service restart job")
	}
	canonical, err := json.Marshal(job)
	if err != nil || !bytes.Equal(payload, canonical) {
		return uuid.Nil, errors.New("noncanonical service restart job")
	}
	now := r.now()
	if job.Version != 1 || job.Operation != "service.restart" || job.ID == uuid.Nil ||
		job.TenantID != r.config.TenantID || job.OrganizationID != r.config.OrganizationID ||
		job.AgentID != r.config.AgentID || job.AgentKeySHA256 != r.config.AgentKeySHA256 ||
		job.RequestedBy == uuid.Nil || job.ApprovedBy == uuid.Nil || job.RequestedBy == job.ApprovedBy ||
		job.ApprovedAt.IsZero() || job.ApprovedAt.After(now) ||
		!now.Before(job.ExpiresAt) || job.ExpiresAt.Sub(job.ApprovedAt) > maxJobLifetime {
		return uuid.Nil, errors.New("service restart job scope, approval or lifetime rejected")
	}
	if _, allowed := r.units[job.Unit]; !allowed {
		return job.ID, errors.New("systemd unit is not allowlisted")
	}
	deadline := now.Add(maxRestartDuration)
	if job.ExpiresAt.Before(deadline) {
		deadline = job.ExpiresAt
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return job.ID, err
	}
	if err := r.claim(job.ID); err != nil {
		return job.ID, err
	}
	if err := r.run(ctx, "--no-pager", "--no-ask-password", "restart", "--", job.Unit); err != nil {
		return job.ID, fmt.Errorf("systemd restart did not complete successfully: %w", err)
	}
	if err := r.run(ctx, "--quiet", "is-active", "--", job.Unit); err != nil {
		return job.ID, fmt.Errorf("systemd active state was not confirmed: %w", err)
	}
	return job.ID, nil
}

func checkReplayDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return errors.New("service restart replay directory must be a private directory with mode 0700")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return errors.New("service restart replay directory must belong to the agent user")
	}
	return nil
}

func (r *ServiceRestarter) claim(id uuid.UUID) error {
	if err := checkReplayDirectory(r.config.ReplayDirectory); err != nil {
		return err
	}
	dir, err := os.OpenRoot(r.config.ReplayDirectory)
	if err != nil {
		return fmt.Errorf("open service restart replay directory: %w", err)
	}
	defer dir.Close()
	file, err := dir.OpenFile(id.String(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("service restart job was already claimed")
	}
	if err != nil {
		return fmt.Errorf("claim service restart job: %w", err)
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return fmt.Errorf("persist service restart claim: %w", err)
	}
	directory, err := dir.Open(".")
	if err != nil {
		return fmt.Errorf("open replay directory for sync: %w", err)
	}
	defer directory.Close()
	if err := directory.Sync(); err != nil {
		return fmt.Errorf("persist replay directory entry: %w", err)
	}
	return nil
}
