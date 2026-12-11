package executor

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func restartFixture(t *testing.T) (ServiceRestartConfig, ServiceRestartJob, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	config := ServiceRestartConfig{
		TenantID: uuid.New(), OrganizationID: uuid.New(), AgentID: uuid.New(),
		AgentKeySHA256: strings.Repeat("a", 64),
		SigningKey:     public, AllowedUnits: []string{"fixture.service"}, ReplayDirectory: directory,
	}
	now := time.Now().UTC()
	job := ServiceRestartJob{
		Version: 1, Operation: "service.restart", ID: uuid.New(), TenantID: config.TenantID,
		OrganizationID: config.OrganizationID, AgentID: config.AgentID, AgentKeySHA256: config.AgentKeySHA256,
		Unit: "fixture.service", RequestedBy: uuid.New(), ApprovedBy: uuid.New(),
		ApprovedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute),
	}
	return config, job, private
}

func signRestart(t *testing.T, job ServiceRestartJob, private ed25519.PrivateKey) ([]byte, []byte) {
	t.Helper()
	payload, err := json.Marshal(job)
	if err != nil {
		t.Fatal(err)
	}
	return payload, ed25519.Sign(private, append([]byte(serviceRestartDomain), payload...))
}

func TestServiceRestartRejectsUnsafeJobs(t *testing.T) {
	config, job, signer := restartFixture(t)
	restart, err := NewServiceRestarter(config)
	if err != nil {
		t.Fatal(err)
	}
	restart.run = func(context.Context, ...string) error {
		t.Fatal("rejected job reached systemctl")
		return nil
	}
	tampered, signature := signRestart(t, job, signer)
	tampered[0] = '['
	if err := restart.Restart(t.Context(), tampered, signature); err == nil {
		t.Fatal("accepted a tampered job")
	}
	payload, _ := signRestart(t, job, signer)
	duplicate := append([]byte(`{"version":1,`), payload[1:]...)
	if err := restart.Restart(t.Context(), duplicate, ed25519.Sign(signer, append([]byte(serviceRestartDomain), duplicate...))); err == nil {
		t.Fatal("accepted duplicate JSON fields")
	}
	for name, modify := range map[string]func(*ServiceRestartJob){
		"wrong operation":      func(j *ServiceRestartJob) { j.Operation = "service.stop" },
		"wrong version":        func(j *ServiceRestartJob) { j.Version = 2 },
		"foreign tenant":       func(j *ServiceRestartJob) { j.TenantID = uuid.New() },
		"foreign org":          func(j *ServiceRestartJob) { j.OrganizationID = uuid.New() },
		"other agent":          func(j *ServiceRestartJob) { j.AgentID = uuid.New() },
		"certificate mismatch": func(j *ServiceRestartJob) { j.AgentKeySHA256 = strings.Repeat("b", 64) },
		"missing approval":     func(j *ServiceRestartJob) { j.ApprovedBy = uuid.Nil },
		"self approval":        func(j *ServiceRestartJob) { j.ApprovedBy = j.RequestedBy },
		"expired":              func(j *ServiceRestartJob) { j.ExpiresAt = job.ApprovedAt },
		"future approval":      func(j *ServiceRestartJob) { j.ApprovedAt = job.ExpiresAt },
		"excessive lifetime":   func(j *ServiceRestartJob) { j.ExpiresAt = job.ApprovedAt.Add(time.Hour) },
		"unlisted unit":        func(j *ServiceRestartJob) { j.Unit = "other.service" },
		"option-like unit":     func(j *ServiceRestartJob) { j.Unit = "--host.service" },
	} {
		t.Run(name, func(t *testing.T) {
			modified := job
			modify(&modified)
			payload, signature := signRestart(t, modified, signer)
			if err := restart.Restart(t.Context(), payload, signature); err == nil {
				t.Fatal("accepted unsafe restart job")
			}
		})
	}
	invalid := config
	invalid.AllowedUnits = []string{"--host.service"}
	if _, err := NewServiceRestarter(invalid); err == nil {
		t.Fatal("accepted unsafe local allowlist")
	}
	if err := (&ServiceRestarter{}).Restart(t.Context(), payload, signature); err == nil {
		t.Fatal("zero-value executor must reject jobs")
	}
}

func TestServiceRestartClaimsOnceAcrossExecutors(t *testing.T) {
	config, job, signer := restartFixture(t)
	payload, signature := signRestart(t, job, signer)
	var invocations atomic.Int32
	var group sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		restart, err := NewServiceRestarter(config)
		if err != nil {
			t.Fatal(err)
		}
		restart.run = func(_ context.Context, args ...string) error {
			want := []string{"--no-pager", "--no-ask-password", "restart", "--", job.Unit}
			if invocations.Add(1) == 2 {
				want = []string{"--quiet", "is-active", "--", job.Unit}
			}
			if !reflect.DeepEqual(args, want) {
				return errors.New("unexpected systemctl arguments")
			}
			return nil
		}
		group.Go(func() { results <- restart.Restart(t.Context(), payload, signature) })
	}
	group.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !strings.Contains(err.Error(), "already claimed") {
			t.Fatal(err)
		}
	}
	if successes != 1 || invocations.Load() != 2 {
		t.Fatalf("successful jobs=%d, invocations=%d", successes, invocations.Load())
	}
}

func TestServiceRestartVerificationFailureConsumesJob(t *testing.T) {
	config, job, signer := restartFixture(t)
	payload, signature := signRestart(t, job, signer)
	restart, err := NewServiceRestarter(config)
	if err != nil {
		t.Fatal(err)
	}
	restart.run = func(_ context.Context, args ...string) error {
		if args[1] == "is-active" {
			return errors.New("inactive")
		}
		return nil
	}
	if err := restart.Restart(t.Context(), payload, signature); err == nil || !strings.Contains(err.Error(), "active state") {
		t.Fatalf("expected verification failure, got %v", err)
	}
	reopened, err := NewServiceRestarter(config)
	if err != nil {
		t.Fatal(err)
	}
	reopened.run = func(context.Context, ...string) error {
		t.Fatal("previously claimed job replayed")
		return nil
	}
	if err := reopened.Restart(t.Context(), payload, signature); err == nil || !strings.Contains(err.Error(), "already claimed") {
		t.Fatalf("expected replay rejection, got %v", err)
	}
}
