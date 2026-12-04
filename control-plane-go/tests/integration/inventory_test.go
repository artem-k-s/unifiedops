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
	if payload.GetAgentId() != id || payload.GetHardware().GetCpuCount() != 4 ||
		payload.GetHardware().GetMemoryTotal() != 8<<30 || payload.GetOperatingSystem().GetName() != "linux" ||
		!persisted.CollectedAt.Equal(observedAt) || persisted.ReceivedAt.IsZero() || !persisted.ReceivedAt.Equal(initial.ReceivedAt) {
		t.Fatalf("unexpected stored inventory: %s", persisted.Report)
	}

	report.Hardware.CpuCount = 8
	report.ServiceInventory = &pb.ServiceInventory{}
	report.PackageInventory = &pb.PackageInventory{}
	report.CollectedAt = timestamppb.New(observedAt.Add(time.Second))
	if _, err := client.ReportInventory(ownerCtx, report); err != nil {
		t.Fatal(err)
	}
	updated := readInventory(viewer, http.StatusOK)
	if !updated.CollectedAt.Equal(observedAt.Add(time.Second)) {
		t.Fatalf("newer snapshot did not replace previous snapshot: %v", updated.CollectedAt)
	}
	if err := protojson.Unmarshal(updated.Report, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.GetServiceInventory() == nil || len(payload.GetServiceInventory().GetServices()) != 0 {
		t.Fatalf("expected the successful empty collection to be retained: %s", updated.Report)
	}
	if payload.GetPackageInventory() == nil || len(payload.GetPackageInventory().GetPackages()) != 0 {
		t.Fatalf("expected the successful empty package collection to be retained: %s", updated.Report)
	}
	if _, err := env.DB.Pool.Exec(ownerCtx, "UPDATE agents SET organization_id = $1 WHERE id = $2", otherOrg, id); err != nil {
		t.Fatal(err)
	}
	readInventory(viewer, http.StatusNotFound)
	readInventory(otherViewer, http.StatusNotFound)
	report.CollectedAt = timestamppb.New(observedAt)
	report.ServiceInventory = nil
	report.PackageInventory = nil
	result, err = client.ReportInventory(otherOrgCtx, report)
	if err != nil || result.GetMessage() != "Inventory saved" {
		t.Fatalf("save first report for new organization: %v, %v", result, err)
	}
	moved := readInventory(otherViewer, http.StatusOK)
	if err := protojson.Unmarshal(moved.Report, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.GetServiceInventory() != nil {
		t.Fatalf("unexpected service data for new organization: %s", moved.Report)
	}
	if payload.GetPackageInventory() != nil {
		t.Fatalf("unexpected package data for new organization: %s", moved.Report)
	}
	readInventory(viewer, http.StatusNotFound)
	if _, err := env.DB.Pool.Exec(ownerCtx, "UPDATE agents SET organization_id = $1 WHERE id = $2", org, id); err != nil {
		t.Fatal(err)
	}
}
