package main

import (
	"strings"
	"testing"

	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"google.golang.org/protobuf/proto"
)

func TestInventoryBudget(t *testing.T) {
	r := &agentv1.InventoryReport{Hardware: &agentv1.Hardware{CpuCount: 2}, ServiceInventory: &agentv1.ServiceInventory{}, PackageInventory: &agentv1.PackageInventory{Packages: []*agentv1.InstalledPackage{{Name: "p"}}}}
	p := r.PackageInventory.Packages[0]
	p.Version = strings.Repeat("x", maxInventoryBytes-100)
	p.Version += strings.Repeat("x", maxInventoryBytes-proto.Size(r))
	if proto.Size(r) != maxInventoryBytes || fitInventory(r) != nil || r.PackageInventory == nil {
		t.Fatal("exact limit rejected")
	}
	p.Version += "x"
	if fitInventory(r) != nil || r.PackageInventory != nil || r.ServiceInventory == nil || r.Hardware.CpuCount != 2 || proto.Size(r) > maxInventoryBytes {
		t.Fatal("unsafe section omission")
	}
	r.AgentId = p.Version + strings.Repeat("a", 200)
	if fitInventory(r) == nil {
		t.Fatal("oversized mandatory data accepted")
	}
}
