package main

import (
	"context"
	"os"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
)

func TestNativeWindowsSnapshot(t *testing.T) {
	if os.Getenv("UO_NATIVE_WINDOWS") != "1" {
		t.Skip("requires Windows with HKLM software")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	r, err := inventorySnapshot(ctx, "test", inventorySources{})
	if err != nil {
		t.Fatal(err)
	}
	if r.GetOperatingSystem().GetName() != "windows" || r.GetHardware().GetCpuCount() < 1 || r.GetHardware().GetMemoryTotal() < 1 ||
		len(r.GetServiceInventory().GetServices()) == 0 || len(r.GetPackageInventory().GetPackages()) == 0 || proto.Size(r) > maxInventoryBytes {
		t.Fatal("incomplete Windows inventory")
	}
}
