package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/ai-devops/control-plane/internal/database"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func testInventoryRoundTrip(t *testing.T, env *TestEnvironment, client, otherClient pb.AgentServiceClient, id string,
	ownerCtx, otherOrgCtx, otherTenantCtx context.Context, tenant, org, otherOrg, externalTenant, externalOrg string) {
	t.Helper()
	viewer := env.CreateTestUser(t, tenant, "inventory-reader", "reader@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, org, "org_viewer")
	env.LoginUser(t, viewer)
	otherViewer := env.CreateTestUser(t, tenant, "outside-org", "outside-org@example.test", "viewer")
	env.AddUserToOrganization(t, otherViewer.ID, otherOrg, "org_viewer")
	env.LoginUser(t, otherViewer)
	externalViewer := env.CreateTestUser(t, externalTenant, "outside-tenant", "outside-tenant@example.test", "admin")
	env.AddUserToOrganization(t, externalViewer.ID, externalOrg, "org_admin")
	env.LoginUser(t, externalViewer)

	path := "/api/v1/agents/" + id + "/inventory"
	readInventory := func(user *TestUser, want int) database.AgentInventory {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, path, user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, want)
		var inventory database.AgentInventory
		if want == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&inventory); err != nil {
				t.Fatal(err)
			}
		}
		return inventory
	}
	readInventory(viewer, http.StatusNotFound)
	readServices := func(user *TestUser, want int) []database.Service {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/agents/"+id+"/services", user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, want)
		if want != http.StatusOK {
			return nil
		}
		var services []database.Service
		if err := json.NewDecoder(response.Body).Decode(&services); err != nil {
			t.Fatal(err)
		}
		if services == nil {
			t.Fatal("expected a JSON array")
		}
		return services
	}
	if _, err := env.DB.Pool.Exec(ownerCtx, `INSERT INTO services (agent_id, name, status) VALUES ($1, 'legacy-service', 'stopped')`, id); err != nil {
		t.Fatal(err)
	}
	if services := readServices(viewer, http.StatusOK); len(services) != 1 || services[0].Name != "legacy-service" {
		t.Fatalf("unexpected legacy services: %+v", services)
	}

	type graphAsset struct {
		ID         string          `json:"id"`
		Kind       string          `json:"kind"`
		Provider   string          `json:"provider"`
		Name       string          `json:"name"`
		ExternalID []string        `json:"external_id"`
		Attributes json.RawMessage `json:"attributes"`
		ObservedAt time.Time       `json:"observed_at"`
	}
	type graphEdge struct {
		Source string `json:"source_id"`
		Target string `json:"target_id"`
		Kind   string `json:"kind"`
	}
	type assetGraph struct {
		AgentID       string       `json:"agent_id"`
		Assets        []graphAsset `json:"assets"`
		Relationships []graphEdge  `json:"relationships"`
	}
	readGraph := func(user *TestUser, want int) assetGraph {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/agents/"+id+"/assets", user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, want)
		var graph assetGraph
		if want == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&graph); err != nil {
				t.Fatal(err)
			}
		}
		return graph
	}
	readGraph(viewer, http.StatusNotFound)

	observedAt := time.Now().UTC().Truncate(time.Microsecond)
	report := &pb.InventoryReport{
		AgentId: id, CollectedAt: timestamppb.New(observedAt),
		Hardware:        &pb.Hardware{CpuCount: 4, MemoryTotal: 8 << 30},
		OperatingSystem: &pb.OperatingSystem{Name: "linux", Architecture: "amd64"},
		ServiceInventory: &pb.ServiceInventory{Services: []*pb.DiscoveredService{
			{Name: "test-service", DisplayName: "Test service", Status: "running", Type: "systemd", Enabled: true},
		}},
		PackageInventory: &pb.PackageInventory{Packages: []*pb.InstalledPackage{
			{Name: "test-package", Version: "2:1.0-1", Architecture: "amd64", Source: "dpkg"},
		}},
		NetworkInventory: &pb.NetworkInventory{Interfaces: []*pb.LocalNetworkInterface{
			{Name: "example-iface", HardwareAddress: "02:00:5e:10:00:00", Mtu: 1500, Up: true,
				Addresses: []string{"192.0.2.9/24", "2001:db8::4/64"}},
		}},
	}
	for _, ctx := range []context.Context{otherOrgCtx, otherTenantCtx} {
		if _, err := client.ReportInventory(ctx, report); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("scope rejection: %v", err)
		}
	}
	if _, err := otherClient.ReportInventory(ownerCtx, report); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("certificate rejection: %v", err)
	}
	readInventory(viewer, http.StatusNotFound)

	report.CollectedAt = nil
	if _, err := client.ReportInventory(ownerCtx, report); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("missing collection time: %v", err)
	}
	report.CollectedAt = timestamppb.New(observedAt)
	result, err := client.ReportInventory(ownerCtx, report)
	if err != nil || result.GetMessage() != "Inventory saved" {
		t.Fatalf("store inventory: %v, %v", result, err)
	}
	initial := readInventory(viewer, http.StatusOK)
	readInventory(otherViewer, http.StatusNotFound)
	readInventory(externalViewer, http.StatusNotFound)
	initialGraph := readGraph(viewer, http.StatusOK)
	readGraph(otherViewer, http.StatusNotFound)
	readGraph(externalViewer, http.StatusNotFound)
	if initialGraph.AgentID != id || len(initialGraph.Assets) != 4 || len(initialGraph.Relationships) != 3 {
		t.Fatalf("unexpected initial asset graph: %+v", initialGraph)
	}
	assetIDs := make(map[string]string)
	for _, asset := range initialGraph.Assets {
		if asset.Provider != "agent" || !asset.ObservedAt.Equal(observedAt) {
			t.Fatalf("unexpected provenance: %+v", asset)
		}
		assetIDs[asset.Kind] = asset.ID
		if asset.Kind == "network_interface" {
			var adapter pb.LocalNetworkInterface
			if err := protojson.Unmarshal(asset.Attributes, &adapter); err != nil {
				t.Fatal(err)
			}
			if asset.Name != "example-iface" || len(asset.ExternalID) != 1 || asset.ExternalID[0] != asset.Name ||
				adapter.GetHardwareAddress() != "02:00:5e:10:00:00" || adapter.GetMtu() != 1500 ||
				!adapter.GetUp() || len(adapter.GetAddresses()) != 2 {
				t.Fatalf("unexpected network interface asset: %+v", asset)
			}
		}
	}
	targetKinds := map[string]string{
		"hosts_service":         "service",
		"has_installed_package": "installed_package",
		"has_network_interface": "network_interface",
	}
	for _, edge := range initialGraph.Relationships {
		if edge.Source != assetIDs["host"] || edge.Target != assetIDs[targetKinds[edge.Kind]] {
			t.Fatalf("unexpected typed relationship: %+v", edge)
		}
	}

	report.Hardware.CpuCount = 99
	for _, observed := range []time.Time{observedAt, observedAt.Add(-time.Hour)} {
		report.CollectedAt = timestamppb.New(observed)
		result, err := client.ReportInventory(ownerCtx, report)
		if err != nil || result.GetMessage() != "Inventory is already current" {
			t.Fatalf("ignore replay or stale snapshot: %v, %v", result, err)
		}
	}
	persisted := readInventory(viewer, http.StatusOK)
	var payload pb.InventoryReport
	if err := protojson.Unmarshal(persisted.Report, &payload); err != nil {
		t.Fatal(err)
	}
	services := payload.GetServiceInventory().GetServices()
	if len(services) != 1 || services[0].GetName() != "test-service" ||
		services[0].GetType() != "systemd" || services[0].GetStatus() != "running" || !services[0].GetEnabled() {
		t.Fatalf("unexpected stored services: %s", persisted.Report)
	}
	packages := payload.GetPackageInventory().GetPackages()
	if len(packages) != 1 || packages[0].GetName() != "test-package" ||
		packages[0].GetVersion() != "2:1.0-1" || packages[0].GetArchitecture() != "amd64" || packages[0].GetSource() != "dpkg" {
		t.Fatalf("unexpected stored packages: %s", persisted.Report)
	}
	adapters := payload.GetNetworkInventory().GetInterfaces()
	if len(adapters) != 1 || adapters[0].GetName() != "example-iface" || adapters[0].GetMtu() != 1500 ||
		!adapters[0].GetUp() || len(adapters[0].GetAddresses()) != 2 {
		t.Fatalf("unexpected stored interfaces: %s", persisted.Report)
	}
	if payload.GetAgentId() != id || payload.GetHardware().GetCpuCount() != 4 ||
		payload.GetHardware().GetMemoryTotal() != 8<<30 || payload.GetOperatingSystem().GetName() != "linux" ||
		!persisted.CollectedAt.Equal(observedAt) || persisted.ReceivedAt.IsZero() || !persisted.ReceivedAt.Equal(initial.ReceivedAt) {
		t.Fatalf("unexpected stored inventory: %s", persisted.Report)
	}

	report.Hardware.CpuCount = 8
	firstServices, firstPackages, firstNetwork := report.ServiceInventory, report.PackageInventory, report.NetworkInventory
	report.ServiceInventory, report.PackageInventory, report.NetworkInventory = nil, nil, nil
	report.CollectedAt = timestamppb.New(observedAt.Add(time.Second))
	if _, err := client.ReportInventory(ownerCtx, report); err != nil {
		t.Fatal(err)
	}
	partialGraph := readGraph(viewer, http.StatusOK)
	if len(partialGraph.Assets) != 4 || len(partialGraph.Relationships) != 3 {
		t.Fatalf("partial snapshot retired known assets: %+v", partialGraph)
	}
	for _, asset := range partialGraph.Assets {
		if asset.Kind != "host" && !asset.ObservedAt.Equal(observedAt) {
			t.Fatalf("partial snapshot refreshed an unobserved asset: %+v", asset)
		}
	}

	report.ServiceInventory = &pb.ServiceInventory{}
	report.PackageInventory = &pb.PackageInventory{}
	report.NetworkInventory = &pb.NetworkInventory{}
	report.CollectedAt = timestamppb.New(observedAt.Add(2 * time.Second))
	if _, err := client.ReportInventory(ownerCtx, report); err != nil {
		t.Fatal(err)
	}
	updated := readInventory(viewer, http.StatusOK)
	if !updated.CollectedAt.Equal(observedAt.Add(2 * time.Second)) {
		t.Fatalf("newer snapshot did not replace previous snapshot: %v", updated.CollectedAt)
	}
	if err := protojson.Unmarshal(updated.Report, &payload); err != nil {
		t.Fatal(err)
	}
	if services := readServices(viewer, http.StatusOK); len(services) != 0 {
		t.Fatalf("empty snapshot returned legacy services: %+v", services)
	}
	if payload.GetServiceInventory() == nil || len(payload.GetServiceInventory().GetServices()) != 0 {
		t.Fatalf("expected the successful empty collection to be retained: %s", updated.Report)
	}
	if payload.GetPackageInventory() == nil || len(payload.GetPackageInventory().GetPackages()) != 0 {
		t.Fatalf("expected the successful empty package collection to be retained: %s", updated.Report)
	}
	if payload.GetNetworkInventory() == nil || len(payload.GetNetworkInventory().GetInterfaces()) != 0 {
		t.Fatalf("expected the successful empty interface collection to be retained: %s", updated.Report)
	}
	emptyGraph := readGraph(viewer, http.StatusOK)
	if len(emptyGraph.Assets) != 1 || emptyGraph.Assets[0].ID != assetIDs["host"] || len(emptyGraph.Relationships) != 0 {
		t.Fatalf("empty snapshot did not retire previous assets and hide their relationships: %+v", emptyGraph)
	}
	report.ServiceInventory, report.PackageInventory, report.NetworkInventory = firstServices, firstPackages, firstNetwork
	report.NetworkInventory.Interfaces[0].Mtu = 9000
	report.NetworkInventory.Interfaces[0].Addresses = []string{"198.51.100.10/24"}
	report.CollectedAt = timestamppb.New(observedAt.Add(3 * time.Second))
	if _, err := client.ReportInventory(ownerCtx, report); err != nil {
		t.Fatal(err)
	}
	restoredGraph := readGraph(viewer, http.StatusOK)
	if len(restoredGraph.Assets) != 4 || len(restoredGraph.Relationships) != 3 {
		t.Fatalf("restored snapshot omitted known assets: %+v", restoredGraph)
	}
	for _, asset := range restoredGraph.Assets {
		if asset.ID != assetIDs[asset.Kind] {
			t.Fatalf("restored asset received a different ID: %+v", asset)
		}
		if asset.Kind == "network_interface" {
			var adapter pb.LocalNetworkInterface
			if err := protojson.Unmarshal(asset.Attributes, &adapter); err != nil {
				t.Fatal(err)
			}
			if !asset.ObservedAt.Equal(report.CollectedAt.AsTime()) || adapter.GetMtu() != 9000 ||
				len(adapter.GetAddresses()) != 1 || adapter.GetAddresses()[0] != "198.51.100.10/24" {
				t.Fatalf("reappearing interface did not refresh its observation: %+v", asset)
			}
		}
	}
	for index := 1; index <= 130; index++ {
		report.ServiceInventory.Services = append(report.ServiceInventory.Services, &pb.DiscoveredService{
			Name: fmt.Sprintf("fixture-%03d.service", index), DisplayName: "Служба", Status: "failed", Type: "systemd",
		})
	}
	report.CollectedAt = timestamppb.New(observedAt.Add(4 * time.Second))
	if _, err := client.ReportInventory(ownerCtx, report); err != nil {
		t.Fatal(err)
	}
	listed := readServices(viewer, http.StatusOK)
	if len(listed) != 131 {
		t.Fatalf("expected 131 services; got %d", len(listed))
	}
	first, last := listed[0], listed[130]
	if first.ID == "" || first.Name != "fixture-001.service" || first.DisplayName != "Служба" ||
		first.Status != "failed" || first.ServiceType != "systemd" || !first.LastSeenAt.Equal(report.CollectedAt.AsTime()) ||
		last.Name != "test-service" || !last.Enabled {
		t.Fatalf("unexpected service data: first=%+v last=%+v", first, last)
	}
	readServices(otherViewer, http.StatusNotFound)
	readServices(externalViewer, http.StatusNotFound)
	if _, err := env.DB.Pool.Exec(ownerCtx, "UPDATE agents SET organization_id = $1 WHERE id = $2", otherOrg, id); err != nil {
		t.Fatal(err)
	}
	readInventory(viewer, http.StatusNotFound)
	readInventory(otherViewer, http.StatusNotFound)
	readGraph(viewer, http.StatusNotFound)
	readGraph(otherViewer, http.StatusNotFound)
	report.CollectedAt = timestamppb.New(observedAt)
	report.ServiceInventory = nil
	report.PackageInventory = nil
	report.NetworkInventory = nil
	result, err = client.ReportInventory(otherOrgCtx, report)
	if err != nil || result.GetMessage() != "Inventory saved" {
		t.Fatalf("save first report for new organization: %v, %v", result, err)
	}
	moved := readInventory(otherViewer, http.StatusOK)
	movedGraph := readGraph(otherViewer, http.StatusOK)
	if len(movedGraph.Assets) != 1 || movedGraph.Assets[0].ID == assetIDs["host"] || len(movedGraph.Relationships) != 0 {
		t.Fatalf("unexpected graph after organization change: %+v", movedGraph)
	}
	readGraph(viewer, http.StatusNotFound)
	if err := protojson.Unmarshal(moved.Report, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.GetServiceInventory() != nil {
		t.Fatalf("unexpected service data for new organization: %s", moved.Report)
	}
	if payload.GetPackageInventory() != nil {
		t.Fatalf("unexpected package data for new organization: %s", moved.Report)
	}
	if payload.GetNetworkInventory() != nil {
		t.Fatalf("unexpected interface data for new organization: %s", moved.Report)
	}
	readInventory(viewer, http.StatusNotFound)
	if _, err := env.DB.Pool.Exec(ownerCtx, "UPDATE agents SET organization_id = $1 WHERE id = $2", org, id); err != nil {
		t.Fatal(err)
	}
}
