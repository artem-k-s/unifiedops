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

func TestIncompletePackageList(t *testing.T) {
	for _, input := range []string{"invalid\tp\t1\tamd64", "installed\tgood\t1\tamd64\ninstalled\t\t1\tamd64\n", strings.Repeat("installed\tp\t1\tamd64\n", maxItems+1)} {
		if got, err := parseDPKG(input); err == nil || got != nil {
			t.Errorf("accepted incomplete list of %d packages", len(got))
		}
	}
}

func TestServiceEnumeration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := `#!/bin/sh
case "$1" in
list-units) printf '%s\n' "$UNITS";;
list-unit-files) echo "a.service enabled enabled";;
*) exit 1;;
esac`
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"null", "a.service loaded active running A\nbroken", `[{"unit":"a.service"},{}]`} {
		t.Setenv("UNITS", bad)
		if got, err := DiscoverServices(t.Context()); err == nil || got != nil {
			t.Errorf("accepted incomplete list: %d", len(got))
		}
	}
	for _, good := range []string{`[{"unit":"a.service","active":"active","sub":"running"}]`, "a.service loaded active running A"} {
		t.Setenv("UNITS", good)
		got, err := DiscoverServices(t.Context())
		if err != nil || len(got) != 1 || !got[0].Enabled {
			t.Errorf("complete list: %v %v", got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := DiscoverServices(ctx); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestCommandBudget(t *testing.T) {
	for _, tc := range []struct {
		script  string
		success bool
	}{
		{"head -c 8388608 /dev/zero", true},
		{"head -c 8388609 /dev/zero", false},
		{"printf partial; exit 1", false},
	} {
		got, err := commandOutput(t.Context(), "sh", "-c", tc.script)
		if tc.success && (err != nil || len(got) != maxCommandBytes) || !tc.success && (err == nil || got != nil) {
			t.Fatalf("got %d bytes, error %v", len(got), err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if data, err := commandOutput(ctx, "sleep", "5"); !errors.Is(err, context.DeadlineExceeded) || data != nil {
		t.Fatalf("deadline: %v", err)
	}
}

func TestPackageFailures(t *testing.T) {
	if got, err := parseRPM("ok\t0\t1\tx64\nbad\t0\t\tx64"); err == nil || got != nil {
		t.Fatal("partial RPM")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := parseAPKContext(ctx, strings.NewReader("P:a\nV:1")); err == nil || got != nil {
		t.Fatal("canceled APK")
	}
	if got, err := parseAPK(strings.NewReader("P:" + strings.Repeat("a", maxFieldBytes+1) + "\nV:1")); err == nil || got != nil {
		t.Fatal("oversized APK field")
	}
}

func TestNativeDPKGInventory(t *testing.T) {
	if os.Getenv("UO_NATIVE_DPKG") != "1" {
		t.Skip("requires Debian with dpkg")
	}
	packages, err := DiscoverPackages(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packages {
		if p.Source == "dpkg" && p.Name == "dpkg" && p.Version != "" && p.Architecture != "" {
			return
		}
	}
	t.Fatal("missing dpkg identity")
}

func TestNativeSystemdInventory(t *testing.T) {
	if os.Getenv("UO_NATIVE_SYSTEMD") != "1" {
		t.Skip("requires a systemd host")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	services, err := DiscoverServices(ctx)
	if err != nil || len(services) == 0 {
		t.Fatalf("systemd enumeration failed: %v", err)
	}
	for _, svc := range services {
		if svc.ServiceType != "systemd" || svc.Name == "" {
			t.Fatal("invalid service identity")
		}
	}
}
