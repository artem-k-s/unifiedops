package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
)

func TestInventorySectionPresence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte("#!/bin/sh\nprintf '%s' \"$UNITS\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNITS", "[]")
	if got := collectServiceInventory(t.Context()); got == nil || len(got.Services) != 0 {
		t.Fatal("lost authoritative empty section")
	}
	t.Setenv("UNITS", `[{"unit":"a.service","active":"active","sub":"running"},`)
	if got := collectServiceInventory(t.Context()); got != nil {
		t.Fatal("published incomplete service list")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if collectPackageInventory(ctx) != nil || collectServiceInventory(ctx) != nil || collectNetworkInventory(ctx) != nil {
		t.Fatal("published canceled section")
	}
}

func TestNativeInventoryPartial(t *testing.T) {
	if os.Getenv("UO_NATIVE_DPKG") != "1" {
		t.Skip("requires Debian with dpkg")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	r, err := inventorySnapshot(ctx, "test", inventorySources{dockerSocket: filepath.Join(t.TempDir(), "missing.sock")})
	if err != nil {
		t.Fatal(err)
	}
	if r.DockerInventory != nil || len(r.GetPackageInventory().GetPackages()) == 0 || r.GetHardware().GetCpuCount() < 1 || r.GetHardware().GetMemoryTotal() < 1 || r.GetOperatingSystem().GetName() != "linux" || proto.Size(r) > maxInventoryBytes {
		t.Fatal("invalid partial snapshot")
	}
}
