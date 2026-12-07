package discovery

import (
	"context"
	"crypto/tls"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vmware/govmomi/simulator"
)

func TestVMwareCollectorRejectsUnsafeEndpointConfiguration(t *testing.T) {
	for _, endpoint := range []string{
		"http://vcenter.example.test", "vcenter.example.test", "https://",
		"https://username:secret@vcenter.example.test/sdk", "https://vcenter.example.test/rest",
		"https://vcenter.example.test/sdk?query=1", "https://vcenter.example.test/#fragment",
		"https://vcenter.example.test/%73dk",
	} {
		collector, err := NewVMwareCollector(endpoint, "inventory-user", "/password", "")
		if err == nil || collector != nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("unsafe endpoint accepted or reflected in error: %v", err)
		}
	}
	for _, credentials := range [][2]string{{"", "/password"}, {"inventory-user", ""}} {
		if _, err := NewVMwareCollector("https://vcenter.example.test", credentials[0], credentials[1], ""); err == nil {
			t.Fatal("collector accepted missing credentials")
		}
	}
}

func TestVMwareCollectorReadsTLSVCenter(t *testing.T) {
	model := simulator.VPX()
	model.Host = 0
	model.ClusterHost = 2
	model.Machine = 2
	if err := model.Create(); err != nil {
		t.Fatal(err)
	}
	defer model.Remove()
	model.Service.Listen = &url.URL{Host: "127.0.0.1:0", User: url.UserPassword("inventory-user", "fixture-password")}
	model.Service.TLS = &tls.Config{MinVersion: tls.VersionTLS12}
	server := model.Service.NewServer()
	defer server.Close()
	caFile, err := server.CertificateFile()
	if err != nil {
		t.Fatal(err)
	}
	endpoint := *server.URL
	endpoint.User = nil
	passwordFile := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(passwordFile, []byte("fixture-password\r\n"), 0600); err != nil {
		t.Fatal(err)
	}

	collect := func(ca string) (VMwareSnapshot, error) {
		t.Helper()
		collector, err := NewVMwareCollector(endpoint.String(), "inventory-user", passwordFile, ca)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		return collector.Discover(ctx)
	}
	if _, err := collect(""); err == nil {
		t.Fatal("collector trusted the vCenter simulator without its CA")
	}
	snapshot, err := collect(caFile)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.InstanceID == "" || snapshot.Version == "" || snapshot.Name == "" ||
		len(snapshot.Hosts) != 2 || len(snapshot.VMs) != 2 {
		t.Fatalf("invalid normalized snapshot: %+v", snapshot)
	}
	hosts := make(map[string]VMwareHost, len(snapshot.Hosts))
	for _, host := range snapshot.Hosts {
		if host.ID == "" || host.Name == "" || host.CPUThreads < 1 || host.MemoryBytes < 1 || host.ConnectionState == "" {
			t.Fatalf("incomplete host: %+v", host)
		}
		hosts[host.ID] = host
	}
	for _, vm := range snapshot.VMs {
		if vm.ID == "" || vm.Name == "" || vm.PowerState == "" || hosts[vm.HostID].ID == "" ||
			vm.CPUCount < 1 || vm.MemoryMiB < 1 {
			t.Fatalf("incomplete VM: %+v", vm)
		}
	}

	if err := os.WriteFile(passwordFile, []byte("wrong-fixture-password"), 0600); err != nil {
		t.Fatal(err)
	}
	rejected, err := collect(caFile)
	if err == nil || rejected.InstanceID != "" || strings.Contains(err.Error(), "fixture-password") {
		t.Fatalf("rejected credentials returned inventory or leaked the password: %+v, %v", rejected, err)
	}
}
