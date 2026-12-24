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
list-unit-files) printf '%s\n' "$FILES";;
show) if [ "$SHOW" = wait ]; then exec /bin/sleep 5; fi
      printf '%s\n' "$SHOW";;
*) exit 1;;
esac`
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FILES", "a.service enabled enabled")
	for _, bad := range []string{"null", "a.service loaded active running A\nbroken", `[{"unit":"a.service"},{}]`} {
		t.Setenv("UNITS", bad)
		if got, err := DiscoverServices(t.Context()); err == nil || got != nil {
			t.Errorf("accepted incomplete list: %d", len(got))
		}
	}
	for _, good := range []string{`[{"unit":"a.service","load":"loaded","active":"active","sub":"running"}]`, "a.service loaded active running A"} {
		t.Setenv("UNITS", good)
		got, err := DiscoverServices(t.Context())
		if err != nil || len(got) != 1 || !got[0].Enabled {
			t.Errorf("complete list: %v %v", got, err)
		}
	}
	for _, units := range []string{
		`[{"unit":"auditd.service","load":"not-found","active":"inactive","sub":"dead"},{"unit":"a.service","load":"loaded","active":"active","sub":"running"}]`,
		"* connman.service not-found inactive dead\n● NetworkManager.service not-found inactive dead\n* a.service loaded active running",
	} {
		t.Setenv("UNITS", units)
		got, err := DiscoverServices(t.Context())
		if err != nil || len(got) != 1 || got[0].Name != "a" || !got[0].Enabled {
			t.Fatalf("mixed inventory: %v %v", got, err)
		}
	}
	t.Setenv("UNITS", "● missing.service not-found inactive dead")
	if got, err := DiscoverServices(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("only absent units: %v %v", got, err)
	}
	for _, bad := range []string{
		`[{"unit":"a.service","active":"active","sub":"running"}]`,
		"* invalid not-found inactive dead", "● bad.service not-found inactive",
		"a.service loaded active running\na.service not-found inactive dead",
	} {
		t.Setenv("UNITS", bad)
		if got, err := DiscoverServices(t.Context()); err == nil || got != nil {
			t.Errorf("accepted malformed units %q", bad)
		}
	}

	t.Setenv("UNITS", "a.service loaded active running\nworker@one.service loaded inactive dead")
	t.Setenv("FILES", "a.service alias\nworker@.service enabled")
	const alias = "Id=real.service\nNames=real.service a.service\nUnitFileState=enabled-runtime"
	const instance = "Id=worker@one.service\nUnitFileState=disabled"
	t.Setenv("SHOW", instance+"\n\n"+alias)
	got, err := DiscoverServices(t.Context())
	if err != nil || len(got) != 2 || !got[0].Enabled || got[1].Enabled {
		t.Fatalf("alias and instance: %v %v", got, err)
	}
	for _, response := range []string{
		"", instance, alias + "\n\n" + alias, alias + "\nUnitFileState=disabled",
		"Id=real.service\nUnitFileState=enabled",
		"Id=real.service\nNames=real.service other.service\nUnitFileState=enabled",
		"Id=a.service\nUnitFileState=", "Id=a.service\nUnitFileState=alias",
		"Id=a.service\nUnitFileState=unknown", alias + "\nNames=a.service",
	} {
		t.Setenv("SHOW", instance+"\n\n"+response)
		if got, err := DiscoverServices(t.Context()); err == nil || got != nil {
			t.Errorf("accepted invalid show response %q", response)
		}
	}
	const fsck = `systemd-fsck@dev-disk-by\x2duuid-1234\x2dABCD.service`
	const quoted = `"systemd-fsck@dev-disk-by\\x2duuid-1234\\x2dABCD.service"`
	t.Setenv("UNITS", fsck+" loaded inactive dead")
	show := func(names string) string {
		return "Id=" + fsck + "\nNames=" + names + "\nUnitFileState=static"
	}
	t.Setenv("SHOW", show(quoted))
	if got, err := DiscoverServices(t.Context()); err != nil || len(got) != 1 || got[0].Name != strings.TrimSuffix(fsck, ".service") {
		t.Fatalf("escaped instance: %v %v", got, err)
	}
	for _, bad := range []string{
		quoted[1:], quoted[:len(quoted)-1], quoted + "extra.service", quoted + " " + quoted,
		quoted + ` "bad\n.service"`, quoted + ` bad".service`, quoted + ` 'bad.service'`,
		quoted + " " + strings.Repeat("x", maxFieldBytes) + ".service",
	} {
		t.Setenv("SHOW", show(bad))
		if got, err := DiscoverServices(t.Context()); err == nil || got != nil {
			t.Errorf("accepted malformed Names (%d bytes)", len(bad))
		}
	}

	t.Setenv("UNITS", "a.service loaded active running\nb.service loaded active running")
	t.Setenv("FILES", "a.service alias\nb.service alias")
	both := strings.Replace(alias, "Names=", "Names=b.service ", 1)
	reordered := strings.Replace(alias, "a.service", "a.service b.service", 1)
	t.Setenv("SHOW", both+"\n\n"+reordered)
	if got, err := DiscoverServices(t.Context()); err != nil || len(got) != 2 || !got[0].Enabled || !got[1].Enabled {
		t.Fatalf("shared canonical ID: %v %v", got, err)
	}
	for _, response := range []string{
		both, both + "\n\n" + both + "\n\n" + both, alias + "\n\n" + alias,
		both + "\n\n" + strings.ReplaceAll(both, "real.service", "other.service"),
		both + "\n\n" + strings.Replace(both, "enabled-runtime", "disabled", 1),
	} {
		t.Setenv("SHOW", response)
		if got, err := DiscoverServices(t.Context()); err == nil || got != nil {
			t.Errorf("accepted inconsistent alias responses %q", response)
		}
	}
	t.Setenv("SHOW", "wait")
	deadline, stop := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer stop()
	if got, err := DiscoverServices(deadline); !errors.Is(err, context.DeadlineExceeded) || got != nil {
		t.Fatalf("show deadline: %v %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := resolveUnitStates(ctx, []linuxUnit{{Unit: fsck}}, map[string]string{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled resolution: %v", err)
	}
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
