package main

import (
	"errors"
	"log"

	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"google.golang.org/protobuf/proto"
)

const maxInventoryBytes = 4 << 20 // gRPC server receive limit

// Drop the largest optional section first. A prefix would retire unseen assets.
func fitInventory(r *agentv1.InventoryReport) error {
	if proto.Size(r) <= maxInventoryBytes {
		return nil
	}
	sections := []struct {
		name string
		data proto.Message
		omit func()
	}{
		{"packages", r.PackageInventory, func() { r.PackageInventory = nil }},
		{"services", r.ServiceInventory, func() { r.ServiceInventory = nil }},
		{"network", r.NetworkInventory, func() { r.NetworkInventory = nil }},
		{"docker", r.DockerInventory, func() { r.DockerInventory = nil }},
		{"vmware", r.VmwareInventory, func() { r.VmwareInventory = nil }},
		{"snmp", r.SnmpInventory, func() { r.SnmpInventory = nil }},
	}
	for proto.Size(r) > maxInventoryBytes {
		largest, size := -1, -1
		for i, s := range sections {
			if s.data != nil && s.data.ProtoReflect().IsValid() {
				if n := proto.Size(s.data); n > size {
					largest, size = i, n
				}
			}
		}
		if largest < 0 {
			return errors.New("mandatory inventory exceeds gRPC limit")
		}
		log.Printf("Inventory section omitted: %s exceeds remaining report budget", sections[largest].name)
		sections[largest].omit()
		sections[largest].data = nil
	}
	return nil
}
