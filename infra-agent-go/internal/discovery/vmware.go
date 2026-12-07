package discovery

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/vmware/govmomi/session"
	"github.com/vmware/govmomi/view"
	"github.com/vmware/govmomi/vim25"
	"github.com/vmware/govmomi/vim25/debug"
	"github.com/vmware/govmomi/vim25/mo"
	"github.com/vmware/govmomi/vim25/soap"
)

const maxVMwareResponseBytes = 16 << 20
const maxVMwareObjects = 4096
const maxVMwarePasswordBytes = 16 << 10

type VMwareCollector struct {
	endpoint     *url.URL
	username     string
	passwordFile string
	caFile       string
}

type VMwareSnapshot struct {
	InstanceID string
	Name       string
	Version    string
	Build      string
	Hosts      []VMwareHost
	VMs        []VMwareVM
}

type VMwareHost struct {
	ID              string
	Name            string
	ConnectionState string
	Version         string
	CPUThreads      int32
	MemoryBytes     int64
}

type VMwareVM struct {
	ID         string
	Name       string
	PowerState string
	HostID     string
	CPUCount   int32
	MemoryMiB  int32
}

func NewVMwareCollector(endpoint, username, passwordFile, caFile string) (*VMwareCollector, error) {
	address, err := url.Parse(endpoint)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil ||
		(address.Path != "" && address.Path != "/" && address.Path != "/sdk") ||
		address.RawPath != "" || address.ForceQuery || address.RawQuery != "" ||
		address.Fragment != "" || strings.Contains(endpoint, "#") {
		return nil, errors.New("vCenter endpoint must be an HTTPS address with an optional /sdk path")
	}
	if strings.TrimSpace(username) == "" || passwordFile == "" {
		return nil, errors.New("vCenter username and password file are required")
	}
	address.Path = "/sdk"
	if debug.Enabled() {
		return nil, errors.New("vCenter inventory requires SOAP tracing to be disabled")
	}
	return &VMwareCollector{endpoint: address, username: username, passwordFile: passwordFile, caFile: caFile}, nil
}

func (collector *VMwareCollector) Discover(ctx context.Context) (VMwareSnapshot, error) {
	var snapshot VMwareSnapshot
	password, err := readVMwarePassword(collector.passwordFile)
	if err != nil {
		return snapshot, err
	}

	transport := soap.NewClient(collector.endpoint, false)
	defer transport.CloseIdleConnections()
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	transport.DefaultTransport().TLSClientConfig.MinVersion = tls.VersionTLS12
	transport.Transport = vmwareResponseLimit{transport.Transport}
	if collector.caFile != "" {
		if err := transport.SetRootCAs(collector.caFile); err != nil {
			return snapshot, errors.New("cannot load the vCenter CA file")
		}
	}
	client, err := vim25.NewClient(ctx, transport)
	if err != nil {
		return snapshot, errors.New("cannot connect to the vCenter SDK")
	}
	about := client.ServiceContent.About
	if about.ApiType != "VirtualCenter" || client.ServiceContent.SessionManager == nil || client.ServiceContent.ViewManager == nil {
		return snapshot, errors.New("vCenter inventory requires a vCenter server")
	}
	instanceID, err := uuid.Parse(about.InstanceUuid)
	if err != nil || instanceID == uuid.Nil || about.Name == "" {
		return snapshot, errors.New("vCenter did not report a valid instance identity")
	}

	manager := session.NewManager(client)
	if err := manager.Login(ctx, url.UserPassword(collector.username, password)); err != nil {
		return snapshot, errors.New("vCenter login failed")
	}
	defer closeVMwareSession(ctx, manager)
	inventory, err := view.NewManager(client).CreateContainerView(
		ctx, client.ServiceContent.RootFolder, []string{"HostSystem", "VirtualMachine"}, true,
	)
	if err != nil {
		return snapshot, errors.New("cannot open the vCenter inventory")
	}
	defer closeVMwareView(ctx, inventory)

	var hosts []mo.HostSystem
	if err := inventory.Retrieve(ctx, []string{"HostSystem"}, []string{
		"name", "runtime.connectionState", "summary.config.product.version",
		"summary.hardware.numCpuThreads", "summary.hardware.memorySize",
	}, &hosts); err != nil {
		return snapshot, errors.New("cannot read the vCenter host inventory")
	}
	if len(hosts) > maxVMwareObjects {
		return snapshot, errors.New("vCenter inventory exceeds the object limit")
	}
	var vms []mo.VirtualMachine
	if err := inventory.Retrieve(ctx, []string{"VirtualMachine"}, []string{
		"name", "runtime.powerState", "runtime.host", "summary.config.numCpu", "summary.config.memorySizeMB",
	}, &vms); err != nil {
		return snapshot, errors.New("cannot read the vCenter virtual machine inventory")
	}
	if len(hosts)+len(vms) > maxVMwareObjects {
		return snapshot, errors.New("vCenter inventory exceeds the object limit")
	}

	snapshot = VMwareSnapshot{InstanceID: instanceID.String(), Name: about.Name, Version: about.Version, Build: about.Build}
	for _, host := range hosts {
		if host.Reference().Value == "" || strings.TrimSpace(host.Name) == "" {
			return VMwareSnapshot{}, errors.New("vCenter returned a host with incomplete identity")
		}
		item := VMwareHost{
			ID: host.Reference().Value, Name: host.Name, ConnectionState: string(host.Runtime.ConnectionState),
		}
		if hardware := host.Summary.Hardware; hardware != nil {
			item.CPUThreads, item.MemoryBytes = max(0, int32(hardware.NumCpuThreads)), max(0, hardware.MemorySize)
		}
		if product := host.Summary.Config.Product; product != nil {
			item.Version = product.Version
		}
		snapshot.Hosts = append(snapshot.Hosts, item)
	}
	for _, vm := range vms {
		if vm.Reference().Value == "" || strings.TrimSpace(vm.Name) == "" {
			return VMwareSnapshot{}, errors.New("vCenter returned a virtual machine with incomplete identity")
		}
		item := VMwareVM{
			ID: vm.Reference().Value, Name: vm.Name, PowerState: string(vm.Runtime.PowerState),
			CPUCount: max(0, vm.Summary.Config.NumCpu), MemoryMiB: max(0, vm.Summary.Config.MemorySizeMB),
		}
		if host := vm.Runtime.Host; host != nil {
			item.HostID = host.Value
		}
		snapshot.VMs = append(snapshot.VMs, item)
	}
	return snapshot, nil
}

func readVMwarePassword(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("vCenter password file must be a readable regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("cannot read the vCenter password file")
	}
	defer file.Close()
	value, err := io.ReadAll(io.LimitReader(file, maxVMwarePasswordBytes+1))
	if err != nil || len(value) > maxVMwarePasswordBytes {
		return "", errors.New("cannot read the vCenter password file")
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(value), "\n"), "\r")
	if password == "" {
		return "", errors.New("vCenter password file is empty")
	}
	return password, nil
}

func closeVMwareView(ctx context.Context, inventory *view.ContainerView) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	_ = inventory.Destroy(cleanupCtx)
}

func closeVMwareSession(ctx context.Context, manager *session.Manager) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	_ = manager.Logout(cleanupCtx)
}

type vmwareResponseLimit struct{ http.RoundTripper }

func (transport vmwareResponseLimit) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.RoundTripper.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	if response.ContentLength > maxVMwareResponseBytes {
		response.Body.Close()
		return nil, errors.New("vCenter response exceeds the size limit")
	}
	response.Body = struct {
		io.Reader
		io.Closer
	}{Reader: io.LimitReader(response.Body, maxVMwareResponseBytes), Closer: response.Body}
	return response, nil
}
