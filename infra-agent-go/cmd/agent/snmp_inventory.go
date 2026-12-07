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

const maxSNMPSnapshotBytes = 1 << 20

func configuredSNMPCollector() *discovery.SNMPCollector {
	target := os.Getenv("UNIFIEDOPS_SNMP_TARGET")
	if target == "" {
		return nil
	}
	collector, err := discovery.NewSNMPCollector(target, os.Getenv("UNIFIEDOPS_SNMP_USERNAME"),
		os.Getenv("UNIFIEDOPS_SNMP_AUTH_PASSWORD_FILE"), os.Getenv("UNIFIEDOPS_SNMP_PRIV_PASSWORD_FILE"))
	if err != nil {
		log.Printf("SNMP inventory unavailable: %v", err)
		return nil
	}
	return collector
}

func collectSNMPInventory(ctx context.Context, collector *discovery.SNMPCollector) *agentv1.SNMPInventory {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	snapshot, err := collector.Discover(ctx)
	if err != nil {
		log.Printf("SNMP inventory unavailable: %v", err)
		return nil
	}
	inventory := &agentv1.SNMPInventory{
		EngineId: snapshot.EngineID, Name: snapshot.Name, Description: snapshot.Description, SystemOid: snapshot.SystemOID,
		Interfaces: make([]*agentv1.SNMPInterface, 0, len(snapshot.Interfaces)),
	}
	for _, adapter := range snapshot.Interfaces {
		inventory.Interfaces = append(inventory.Interfaces, &agentv1.SNMPInterface{
			Index: adapter.Index, Name: adapter.Name, Description: adapter.Description, Type: adapter.Type,
			Mtu: adapter.MTU, HardwareAddress: adapter.HardwareAddress, AdminStatus: adapter.AdminStatus, OperStatus: adapter.OperStatus,
		})
	}
	if proto.Size(inventory) > maxSNMPSnapshotBytes {
		log.Print("SNMP inventory unavailable: snapshot exceeds the size limit")
		return nil
	}
	return inventory
}
