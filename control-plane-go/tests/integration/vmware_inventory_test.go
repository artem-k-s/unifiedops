package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/ai-devops/control-plane/internal/database"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func testVMwareInventoryRoundTrip(t *testing.T, env *TestEnvironment, client pb.AgentServiceClient, ctx context.Context, id, tenant, org, otherOrg string) {
	t.Helper()
	viewer := env.CreateTestUser(t, tenant, "vmware-inventory-reader", "vmware@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, org, "org_viewer")
	env.LoginUser(t, viewer)
	outsider := env.CreateTestUser(t, tenant, "vmware-outside-org", "outside-vmware@example.test", "viewer")
	env.AddUserToOrganization(t, outsider.ID, otherOrg, "org_viewer")
	env.LoginUser(t, outsider)

	type asset struct {
		ID         string    `json:"id"`
		Kind       string    `json:"kind"`
		Provider   string    `json:"provider"`
		Name       string    `json:"name"`
		ExternalID []string  `json:"external_id"`
		ObservedAt time.Time `json:"observed_at"`
	}
	type edge struct {
		Kind   string `json:"kind"`
		Source string `json:"source_id"`
		Target string `json:"target_id"`
	}
	read := func() (map[string]asset, []edge) {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/agents/"+id+"/assets", viewer)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, http.StatusOK)
		var graph struct {
			Assets        []asset `json:"assets"`
			Relationships []edge  `json:"relationships"`
		}
		if err := json.NewDecoder(response.Body).Decode(&graph); err != nil {
			t.Fatal(err)
		}
		assets := make(map[string]asset)
		for _, asset := range graph.Assets {
			switch {
			case asset.Kind == "host":
				assets["gateway"] = asset
			case asset.Provider == "vmware" && len(asset.ExternalID) > 0:
				assets[asset.ExternalID[len(asset.ExternalID)-1]] = asset
			}
		}
		return assets, graph.Relationships
	}
	checkEdge := func(edges []edge, kind, from, to string, want bool) {
		t.Helper()
		for _, edge := range edges {
			if edge.Kind == kind && edge.Source == from && edge.Target == to {
				if !want {
					t.Fatalf("found stale relationship: %+v", edge)
				}
				return
			}
		}
		if want {
			t.Fatalf("missing relationship %s from %s to %s", kind, from, to)
		}
	}

	const center = "2886d328-fd4e-4d7f-9f08-154c9d241806"
	observed := time.Now().UTC().Truncate(time.Microsecond).Add(15 * time.Second)
	report := &pb.InventoryReport{
		AgentId: id, CollectedAt: timestamppb.New(observed),
		VmwareInventory: &pb.VMwareInventory{InstanceId: "invalid", Name: "vCenter fixture"},
	}
	if _, err := client.ReportInventory(ctx, report); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid vCenter instance ID: %v", err)
	}
	snapshot := &pb.VMwareInventory{
		InstanceId: center, Name: "vCenter fixture", Version: "8.0.3",
		Hosts: []*pb.VMwareHost{
			{Id: "host-1", Name: "esxi-first", CpuThreads: 8},
			{Id: "host-2", Name: "esxi-second", CpuThreads: 16},
		},
		VirtualMachines: []*pb.VMwareVirtualMachine{
			{Id: "vm-1", Name: "first-vm", HostId: "host-1", PowerState: "poweredOn", CpuCount: 2},
			{Id: "vm-2", Name: "limited-visibility-vm", HostId: "not-observed", PowerState: "poweredOff"},
		},
	}
	report.VmwareInventory = snapshot
	snapshot.Hosts[1].Id = "host-1"
	if _, err := client.ReportInventory(ctx, report); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("duplicate host ID: %v", err)
	}
	snapshot.Hosts[1].Id = "host-2"
	result, err := client.ReportInventory(ctx, report)
	if err != nil || result.GetMessage() != "Inventory saved" {
		t.Fatalf("store VMware inventory: %v (%v)", result, err)
	}
	initial, initialEdges := read()
	if len(initial) != 6 || initial[center].Kind != "vmware_vcenter" || initial["vm-1"].Kind != "vmware_vm" ||
		len(initial["vm-1"].ExternalID) != 2 || initial["vm-1"].ExternalID[0] != center ||
		!initial["vm-1"].ObservedAt.Equal(observed) {
		t.Fatalf("invalid VMware graph: %+v", initial)
	}
	checkEdge(initialEdges, "observes_vcenter", initial["gateway"].ID, initial[center].ID, true)
	checkEdge(initialEdges, "manages_vmware_host", initial[center].ID, initial["host-1"].ID, true)
	checkEdge(initialEdges, "manages_vmware_vm", initial[center].ID, initial["vm-2"].ID, true)
	checkEdge(initialEdges, "hosts_vmware_vm", initial["host-1"].ID, initial["vm-1"].ID, true)
	checkEdge(initialEdges, "hosts_vmware_vm", initial["host-1"].ID, initial["vm-2"].ID, false)

	westResponse := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/agents/"+id+"/assets", outsider)
	defer westResponse.Body.Close()
	AssertHTTPStatus(t, westResponse, http.StatusNotFound)
	catalog := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/assets?kind=vmware_vm", viewer)
	defer catalog.Body.Close()
	AssertHTTPStatus(t, catalog, http.StatusOK)
	var list struct {
		Assets []database.AssetCatalogItem `json:"assets"`
	}
	if err := json.NewDecoder(catalog.Body).Decode(&list); err != nil || len(list.Assets) != 2 {
		t.Fatalf("VMware VM catalog: %+v (%v)", list, err)
	}

	snapshot.VirtualMachines[0].HostId = "host-2"
	snapshot.VirtualMachines[0].Name = "renamed-vm"
	report.CollectedAt = timestamppb.New(observed.Add(time.Second))
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	moved, movedEdges := read()
	if moved["vm-1"].ID != initial["vm-1"].ID || moved["vm-1"].Name != "renamed-vm" {
		t.Fatalf("VM rename or relocation changed the asset identity: %+v", moved["vm-1"])
	}
	checkEdge(movedEdges, "hosts_vmware_vm", moved["host-1"].ID, moved["vm-1"].ID, false)
	checkEdge(movedEdges, "hosts_vmware_vm", moved["host-2"].ID, moved["vm-1"].ID, true)

	report.CollectedAt = timestamppb.New(observed.Add(2 * time.Second))
	report.Hardware = &pb.Hardware{CpuCount: 2}
	report.VmwareInventory = nil
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	partial, _ := read()
	if len(partial) != len(moved) || !partial["vm-1"].ObservedAt.Equal(moved["vm-1"].ObservedAt) {
		t.Fatalf("unavailable VMware collection changed the observation: %+v", partial)
	}

	report.CollectedAt = timestamppb.New(observed.Add(3 * time.Second))
	report.VmwareInventory = &pb.VMwareInventory{InstanceId: center, Name: snapshot.Name}
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	empty, emptyEdges := read()
	if len(empty) != 2 || empty[center].ID != initial[center].ID {
		t.Fatalf("complete empty collection did not retire observed VMware objects: %+v", empty)
	}
	checkEdge(emptyEdges, "hosts_vmware_vm", moved["host-2"].ID, moved["vm-1"].ID, false)
}
