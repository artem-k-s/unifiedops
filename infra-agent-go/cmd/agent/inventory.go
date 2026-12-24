package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/ai-devops/infra-agent/internal/client"
	"github.com/ai-devops/infra-agent/internal/discovery"
	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type inventorySources struct {
	// Owned by the serial reporting loop. Only updated after collectors.Wait().
	omissions    map[string]uint64
	dockerSocket string
	vmware       *discovery.VMwareCollector
	snmp         *discovery.SNMPCollector
}

func inventorySnapshot(ctx context.Context, agentID string, sources inventorySources) (*agentv1.InventoryReport, error) {
	system, err := host.InfoWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read operating system: %w", err)
	}
	threads, err := cpu.CountsWithContext(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("read logical CPU count: %w", err)
	}
	memory, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read total memory: %w", err)
	}
	report := &agentv1.InventoryReport{
		AgentId: agentID, CollectedAt: timestamppb.Now(),
		Hardware: &agentv1.Hardware{CpuCount: int32(threads), MemoryTotal: int64(memory.Total)},
		OperatingSystem: &agentv1.OperatingSystem{
			Name: system.OS, Version: system.PlatformVersion,
			Kernel: system.KernelVersion, Architecture: system.KernelArch,
		},
	}
	// Enumerate independently so either source can use the full collection budget.
	var collectors sync.WaitGroup
	collectors.Go(func() { report.ServiceInventory = collectServiceInventory(ctx) })
	collectors.Go(func() { report.PackageInventory = collectPackageInventory(ctx) })
	collectors.Go(func() { report.NetworkInventory = collectNetworkInventory(ctx) })
	if sources.dockerSocket != "" {
		collectors.Go(func() { report.DockerInventory = collectDockerInventory(ctx, sources.dockerSocket) })
	}
	if sources.vmware != nil {
		collectors.Go(func() { report.VmwareInventory = collectVMwareInventory(ctx, sources.vmware) })
	}
	if sources.snmp != nil {
		collectors.Go(func() { report.SnmpInventory = collectSNMPInventory(ctx, sources.snmp) })
	}
	collectors.Wait()
	if err := sources.fitInventory(report); err != nil {
		return nil, err
	}
	return report, nil
}

func collectServiceInventory(ctx context.Context) *agentv1.ServiceInventory {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	services, err := discovery.DiscoverServices(ctx)
	if err != nil {
		return nil
	}

	inventory := &agentv1.ServiceInventory{Services: make([]*agentv1.DiscoveredService, 0, len(services))}
	for _, service := range services {
		inventory.Services = append(inventory.Services, &agentv1.DiscoveredService{
			Name: service.Name, DisplayName: service.DisplayName, Status: service.Status,
			Type: service.ServiceType, Enabled: service.Enabled,
		})
	}
	if ctx.Err() != nil {
		return nil
	}
	return inventory
}

func collectPackageInventory(ctx context.Context) *agentv1.PackageInventory {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	packages, err := discovery.DiscoverPackages(ctx)
	if err != nil {
		return nil
	}

	inventory := &agentv1.PackageInventory{Packages: make([]*agentv1.InstalledPackage, 0, len(packages))}
	for _, pkg := range packages {
		inventory.Packages = append(inventory.Packages, &agentv1.InstalledPackage{
			Name: pkg.Name, Version: pkg.Version, Architecture: pkg.Architecture, Source: pkg.Source,
		})
	}
	if ctx.Err() != nil {
		return nil
	}
	return inventory
}

func collectNetworkInventory(ctx context.Context) *agentv1.NetworkInventory {
	interfaces, err := discovery.DiscoverNetworkInterfaces(ctx)
	if err != nil {
		return nil
	}
	inventory := &agentv1.NetworkInventory{Interfaces: make([]*agentv1.LocalNetworkInterface, 0, len(interfaces))}
	for _, adapter := range interfaces {
		inventory.Interfaces = append(inventory.Interfaces, &agentv1.LocalNetworkInterface{
			Name: adapter.Name, HardwareAddress: adapter.HardwareAddress, Mtu: int32(adapter.MTU),
			Up: adapter.Up, Addresses: adapter.Addresses,
		})
	}
	if ctx.Err() != nil {
		return nil
	}
	return inventory
}

func runInventory(ctx context.Context, conn *client.GRPCClient, agentID string, interval time.Duration, sources inventorySources) {
	sources.omissions = make(map[string]uint64)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		collectionCtx, cancelCollection := context.WithTimeout(ctx, 15*time.Second)
		report, err := inventorySnapshot(collectionCtx, agentID, sources)
		cancelCollection()
		if err == nil {
			reportCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			_, err = conn.ReportInventory(reportCtx, report)
			cancel()
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("Inventory report failed: %v", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
