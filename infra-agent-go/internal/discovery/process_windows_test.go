package discovery

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// An inherited child with detached output must also be contained by the job.
func TestCollectorJob(t *testing.T) {
	dir := os.Getenv("UO_JOB_TEST_DIR")
	switch os.Getenv("UO_JOB_TEST_ROLE") {
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=^TestCollectorJob$")
		if err := os.Setenv("UO_JOB_TEST_ROLE", "child"); err != nil {
			t.Fatal(err)
		}
		if err := child.Run(); err != nil {
			t.Fatal(err)
		}
		return
	case "child":
		if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		if err := os.WriteFile(filepath.Join(dir, "survived"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir = t.TempDir()
	t.Setenv("UO_JOB_TEST_DIR", dir)
	t.Setenv("UO_JOB_TEST_ROLE", "parent")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { _, err := commandOutput(ctx, os.Args[0], "-test.run=^TestCollectorJob$"); result <- err }()
	for {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		select {
		case err := <-result:
			t.Fatalf("collector exited before child startup: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	time.Sleep(2100 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "survived")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("child escaped job")
	}
}
