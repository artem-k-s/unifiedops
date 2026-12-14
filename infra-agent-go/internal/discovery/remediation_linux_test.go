package discovery

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The grandchild must not outlive cancellation even when it closes stdout.
func TestCollectorProcessTree(t *testing.T) {
	for _, mode := range []string{"deadline", "overflow", "exit"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("MARK", filepath.Join(dir, "survived"))
			t.Setenv("MODE", mode)
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			data, err := commandOutput(ctx, "sh", "-c", `
 (sh -c 'sleep 1; echo leaked > "$MARK"' >/dev/null & wait) &
 case "$MODE" in
 overflow) head -c 8388609 /dev/zero;;
 exit) exit 0;;
 esac
 wait`)
			if mode == "deadline" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("deadline: %v", err)
			}
			if mode == "overflow" && (!errors.Is(err, errIncomplete) || data != nil) {
				t.Fatalf("overflow: %v", err)
			}
			time.Sleep(1100 * time.Millisecond)
			if _, err := os.Stat(os.Getenv("MARK")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("descendant survived")
			}
		})
	}
}

func TestSystemdEnabledEvidence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(`#!/bin/sh
case "$1" in
list-units) echo 'worker@a.service loaded active running Worker';;
list-unit-files) printf '%s\n' "$FILES";;
show) printf '%s\n' "$SHOW";;
*) exit 1;;
esac`), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		files, show   string
		enabled, fail bool
	}{
		{"worker@.service enabled", "Id=worker@a.service\nUnitFileState=disabled", false, false},
		{"worker@.service disabled", "Id=worker@a.service\nUnitFileState=enabled", true, false},
		{"worker@a.service enabled-runtime", "", true, false},
		{"worker@a.service static", "", false, false},
		{"worker@a.service unknown", "", false, true},
		{"worker@a.service enabled\nworker@a.service disabled", "", false, true},
		{"", "", false, true},
		{"", "Id=other.service\nUnitFileState=enabled", false, true},
	} {
		t.Setenv("FILES", tc.files)
		t.Setenv("SHOW", tc.show)
		got, err := DiscoverServices(t.Context())
		if tc.fail {
			if err == nil || got != nil {
				t.Errorf("accepted missing or conflicting evidence %q", tc.files)
			}
			continue
		}
		if err != nil || len(got) != 1 || got[0].Enabled != tc.enabled {
			t.Errorf("%q: %v %v", strings.TrimSpace(tc.files), got, err)
		}
	}
}
