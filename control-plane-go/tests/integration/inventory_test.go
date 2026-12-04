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
	if payload.GetAgentId() != id || payload.GetHardware().GetCpuCount() != 4 ||
		payload.GetHardware().GetMemoryTotal() != 8<<30 || payload.GetOperatingSystem().GetName() != "linux" ||
		!persisted.CollectedAt.Equal(observedAt) || persisted.ReceivedAt.IsZero() || !persisted.ReceivedAt.Equal(initial.ReceivedAt) {
		t.Fatalf("unexpected stored inventory: %s", persisted.Report)
	}

	report.Hardware.CpuCount = 8
	report.CollectedAt = timestamppb.New(observedAt.Add(time.Second))
	if _, err := client.ReportInventory(ownerCtx, report); err != nil {
		t.Fatal(err)
	}
	updated := readInventory(viewer, http.StatusOK)
	if !updated.CollectedAt.Equal(observedAt.Add(time.Second)) {
		t.Fatalf("newer snapshot did not replace previous snapshot: %v", updated.CollectedAt)
	}
	if _, err := env.DB.Pool.Exec(ownerCtx, "UPDATE agents SET organization_id = $1 WHERE id = $2", otherOrg, id); err != nil {
		t.Fatal(err)
	}
	readInventory(viewer, http.StatusNotFound)
	readInventory(otherViewer, http.StatusNotFound)
	report.CollectedAt = timestamppb.New(observedAt)
	result, err = client.ReportInventory(otherOrgCtx, report)
	if err != nil || result.GetMessage() != "Inventory saved" {
		t.Fatalf("save first report for new organization: %v, %v", result, err)
	}
	readInventory(otherViewer, http.StatusOK)
	readInventory(viewer, http.StatusNotFound)
	if _, err := env.DB.Pool.Exec(ownerCtx, "UPDATE agents SET organization_id = $1 WHERE id = $2", org, id); err != nil {
		t.Fatal(err)
	}
}
