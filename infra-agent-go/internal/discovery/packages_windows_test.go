package discovery

import (
	"context"
	"os"
	"testing"
)

func TestWindowsInventoryCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if services, err := DiscoverServices(ctx); err == nil || services != nil {
		t.Fatal("canceled services")
	}
	if packages, err := DiscoverPackages(ctx); err == nil || packages != nil {
		t.Fatal("canceled packages")
	}
}

func TestNativeWindowsInventory(t *testing.T) {
	if os.Getenv("UO_NATIVE_WINDOWS") != "1" {
		t.Skip("requires a Windows host with HKLM software")
	}
	services, err := DiscoverServices(t.Context())
	if err != nil || len(services) == 0 {
		t.Fatalf("service enumeration failed: %v", err)
	}
	packages, err := DiscoverPackages(t.Context())
	if err != nil || len(packages) == 0 {
		t.Fatalf("software enumeration failed: %v", err)
	}
	for _, p := range packages {
		if p.Name == "" || p.Source != "windows-uninstall" {
			t.Fatal("invalid Windows package")
		}
	}
}
