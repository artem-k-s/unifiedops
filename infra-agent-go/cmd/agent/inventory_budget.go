package main

import (
	"errors"
	"log"

	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"google.golang.org/protobuf/proto"
)

const maxInventoryBytes = 4 << 20 // gRPC server receive limit

// Drop the largest optional section first. A prefix would retire unseen assets.
func (sources inventorySources) fitInventory(r *agentv1.InventoryReport) error {
	sections := []struct {
		name     string
		expected bool
		data     proto.Message
		omit     func()
	}{
		{"packages", true, r.PackageInventory, func() { r.PackageInventory = nil }},
		{"services", true, r.ServiceInventory, func() { r.ServiceInventory = nil }},
		{"network", true, r.NetworkInventory, func() { r.NetworkInventory = nil }},
		{"docker", sources.dockerSocket != "", r.DockerInventory, func() { r.DockerInventory = nil }},
		{"vmware", sources.vmware != nil, r.VmwareInventory, func() { r.VmwareInventory = nil }},
		{"snmp", sources.snmp != nil, r.SnmpInventory, func() { r.SnmpInventory = nil }},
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
		sections[largest].omit()
		sections[largest].data = nil
	}
	for _, section := range sections {
		if !section.expected {
			continue
		}
		reason := ""
		switch {
		case section.data == nil:
			reason = "report_budget"
		case !section.data.ProtoReflect().IsValid():
			reason = "unavailable"
		}
		sources.observeSection(section.name, reason)
	}
	return nil
}

// Only fixed section and reason identifiers enter the log. This describes the
// local snapshot, not delivery, server freshness, or the number of lost assets.
func (s inventorySources) observeSection(name, reason string) {
	if s.omissions == nil {
		return
	}
	count := s.omissions[name]
	if reason == "" {
		if count > 0 {
			log.Printf("inventory section=%s recovered_after=%d", name, count)
			delete(s.omissions, name)
		}
		return
	}
	count++
	s.omissions[name] = count
	if count == 1 || count == 3 || count%12 == 0 {
		log.Printf("inventory section=%s omitted reason=%s consecutive=%d", name, reason, count)
	}
}
