package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/ai-devops/infra-agent/internal/discovery"
	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"google.golang.org/protobuf/proto"
)

const maxVMwareSnapshotBytes = 1 << 20

func configuredVMwareCollector() *discovery.VMwareCollector {
	endpoint := os.Getenv("UNIFIEDOPS_VMWARE_ENDPOINT")
	if endpoint == "" {
		return nil
	}
	collector, err := discovery.NewVMwareCollector(endpoint, os.Getenv("UNIFIEDOPS_VMWARE_USERNAME"),
		os.Getenv("UNIFIEDOPS_VMWARE_PASSWORD_FILE"), os.Getenv("UNIFIEDOPS_VMWARE_CA_FILE"))
	if err != nil {
		log.Printf("VMware inventory unavailable: %v", err)
		return nil
	}
	return collector
}

func collectVMwareInventory(ctx context.Context, collector *discovery.VMwareCollector) *agentv1.VMwareInventory {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	snapshot, err := collector.Discover(ctx)
	if err != nil {
		log.Printf("VMware inventory unavailable: %v", err)
		return nil
	}
	inventory := &agentv1.VMwareInventory{
		InstanceId: snapshot.InstanceID, Name: snapshot.Name, Version: snapshot.Version, Build: snapshot.Build,
		Hosts:           make([]*agentv1.VMwareHost, 0, len(snapshot.Hosts)),
		VirtualMachines: make([]*agentv1.VMwareVirtualMachine, 0, len(snapshot.VMs)),
	}
	for _, host := range snapshot.Hosts {
		inventory.Hosts = append(inventory.Hosts, &agentv1.VMwareHost{
			Id: host.ID, Name: host.Name, ConnectionState: host.ConnectionState,
			Version: host.Version, CpuThreads: host.CPUThreads, MemoryBytes: host.MemoryBytes,
		})
	}
	for _, vm := range snapshot.VMs {
		inventory.VirtualMachines = append(inventory.VirtualMachines, &agentv1.VMwareVirtualMachine{
			Id: vm.ID, Name: vm.Name, PowerState: vm.PowerState, HostId: vm.HostID,
			CpuCount: vm.CPUCount, MemoryMib: vm.MemoryMiB,
		})
	}
	if proto.Size(inventory) > maxVMwareSnapshotBytes {
		log.Print("VMware inventory unavailable: snapshot exceeds the size limit")
		return nil
	}
	return inventory
}
