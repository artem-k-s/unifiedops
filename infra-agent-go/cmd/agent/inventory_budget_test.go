package main

import (
	"bytes"
	"log"
	"strings"
	"testing"

	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"google.golang.org/protobuf/proto"
)

func TestInventoryBudget(t *testing.T) {
	sources := inventorySources{}
	r := &agentv1.InventoryReport{Hardware: &agentv1.Hardware{CpuCount: 2}, ServiceInventory: &agentv1.ServiceInventory{}, PackageInventory: &agentv1.PackageInventory{Packages: []*agentv1.InstalledPackage{{Name: "p"}}}}
	p := r.PackageInventory.Packages[0]
	p.Version = strings.Repeat("x", maxInventoryBytes-100)
	p.Version += strings.Repeat("x", maxInventoryBytes-proto.Size(r))
	if proto.Size(r) != maxInventoryBytes || sources.fitInventory(r) != nil || r.PackageInventory == nil {
		t.Fatal("exact limit rejected")
	}
	p.Version += "x"
	if sources.fitInventory(r) != nil || r.PackageInventory != nil || r.ServiceInventory == nil || r.Hardware.CpuCount != 2 || proto.Size(r) > maxInventoryBytes {
		t.Fatal("unsafe section omission")
	}
	r.AgentId = p.Version + strings.Repeat("a", 200)
	if sources.fitInventory(r) == nil {
		t.Fatal("oversized mandatory data accepted")
	}
}

func TestRepeatedInventoryOmission(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	s := inventorySources{omissions: map[string]uint64{}}
	for i := 1; i <= 12; i++ {
		r := &agentv1.InventoryReport{PackageInventory: &agentv1.PackageInventory{Packages: []*agentv1.InstalledPackage{{Name: "private-marker", Version: strings.Repeat("x", maxInventoryBytes)}}}, ServiceInventory: &agentv1.ServiceInventory{}, NetworkInventory: &agentv1.NetworkInventory{}}
		if err := s.fitInventory(r); err != nil || r.PackageInventory != nil || r.ServiceInventory == nil || s.omissions["packages"] != uint64(i) || len(s.omissions) != 1 {
			t.Fatalf("cycle %d: %v", i, err)
		}
	}
	if strings.Count(buf.String(), "reason=report_budget") != 3 || strings.Contains(buf.String(), "private-marker") || !strings.Contains(buf.String(), "consecutive=3\n") {
		t.Fatal("unsafe or missing omission diagnostics")
	}
	r := &agentv1.InventoryReport{PackageInventory: &agentv1.PackageInventory{}, NetworkInventory: &agentv1.NetworkInventory{}}
	if err := s.fitInventory(r); err != nil || s.omissions["packages"] != 0 || s.omissions["services"] != 1 || !strings.Contains(buf.String(), "packages recovered_after=12") || !strings.Contains(buf.String(), "services omitted reason=unavailable") {
		t.Fatal("incorrect recovery or unavailable diagnostic")
	}
}
