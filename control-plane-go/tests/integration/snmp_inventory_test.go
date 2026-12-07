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

func testSNMPInventoryRoundTrip(t *testing.T, env *TestEnvironment, client pb.AgentServiceClient, ctx context.Context, id, tenant, org, otherOrg string) {
	t.Helper()
	viewer := env.CreateTestUser(t, tenant, "snmp-inventory-reader", "snmp@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, org, "org_viewer")
	env.LoginUser(t, viewer)
	outsider := env.CreateTestUser(t, tenant, "snmp-outside-org", "outside-snmp@example.test", "viewer")
	env.AddUserToOrganization(t, outsider.ID, otherOrg, "org_viewer")
	env.LoginUser(t, outsider)

	readCatalog := func(kind string, user *TestUser, size int) []database.AssetCatalogItem {
		t.Helper()
		path := "/api/v1/assets?kind=" + kind
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, path, user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, http.StatusOK)
		var catalog struct {
			Assets []database.AssetCatalogItem `json:"assets"`
		}
		if err := json.NewDecoder(response.Body).Decode(&catalog); err != nil || len(catalog.Assets) != size {
			t.Fatalf("unexpected %s catalog: %+v (%v)", kind, catalog, err)
		}
		return catalog.Assets
	}
	readDetail := func(assetID string, user *TestUser, want int) database.AssetDetail {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/assets/"+assetID, user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, want)
		var asset database.AssetDetail
		if want == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&asset); err != nil {
				t.Fatal(err)
			}
		}
		return asset
	}

	observed := time.Now().UTC().Truncate(time.Microsecond).Add(24 * time.Second)
	report := &pb.InventoryReport{
		AgentId: id, CollectedAt: timestamppb.New(observed),
		SnmpInventory: &pb.SNMPInventory{EngineId: "invalid", Name: "inventory switch"},
	}
	if _, err := client.ReportInventory(ctx, report); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid SNMP engine ID: %v", err)
	}
	const engine = "800000000911"
	snapshot := &pb.SNMPInventory{
		EngineId: engine, Name: "inventory switch", SystemOid: ".1.3.6.1.4.1.99999",
		Interfaces: []*pb.SNMPInterface{
			{Index: 3, Name: "uplink", Mtu: 1500, AdminStatus: "up", OperStatus: "down"},
			{Index: 3, Name: "second"},
		},
	}
	report.SnmpInventory = snapshot
	if _, err := client.ReportInventory(ctx, report); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("repeated SNMP interface index: %v", err)
	}
	snapshot.Interfaces[1].Index = 5
	result, err := client.ReportInventory(ctx, report)
	if err != nil || result.GetMessage() != "Inventory saved" {
		t.Fatalf("store SNMP inventory: %v (%v)", result, err)
	}
	readCatalog("snmp_device", outsider, 0)
	readCatalog("snmp_interface", outsider, 0)
	deviceID := readCatalog("snmp_device", viewer, 1)[0].ID
	ports := readCatalog("snmp_interface", viewer, 2)
	var uplink string
	for _, port := range ports {
		if port.Name == "uplink" {
			uplink = port.ID
		}
	}
	readDetail(deviceID, outsider, http.StatusNotFound)
	device := readDetail(deviceID, viewer, http.StatusOK)
	if device.RelationshipTotal != 3 || !device.ObservedAt.Equal(observed) {
		t.Fatalf("unexpected device links or observation: %+v", device)
	}
	port := readDetail(uplink, viewer, http.StatusOK)
	if port.Provider != "snmp" || port.RelationshipTotal != 1 || port.Relationships[0].PeerID != deviceID ||
		port.Relationships[0].Kind != "has_snmp_interface" || port.Relationships[0].Direction != "incoming" {
		t.Fatalf("port did not link back to its device: %+v", port)
	}

	snapshot.Interfaces[0].Name = "renamed uplink"
	snapshot.Interfaces[0].Mtu = 9000
	report.CollectedAt = timestamppb.New(observed.Add(time.Second))
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	renamed := readDetail(uplink, viewer, http.StatusOK)
	var attributes struct {
		MTU int `json:"mtu"`
	}
	if err := json.Unmarshal(renamed.Attributes, &attributes); err != nil || attributes.MTU != 9000 || renamed.Name != "renamed uplink" {
		t.Fatalf("port did not retain identity across updates: %+v (%v)", renamed, err)
	}
	report.CollectedAt = timestamppb.New(observed.Add(2 * time.Second))
	report.Hardware = &pb.Hardware{CpuCount: 2}
	report.SnmpInventory = nil
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	old := readDetail(uplink, viewer, http.StatusOK)
	if old.ObservedInLatestSnapshot || !old.ObservedAt.Equal(renamed.ObservedAt) {
		t.Fatalf("omitted SNMP collection updated the previous observation: %+v", old)
	}
	report.CollectedAt = timestamppb.New(observed.Add(3 * time.Second))
	report.SnmpInventory = &pb.SNMPInventory{EngineId: engine, Name: snapshot.Name}
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	readDetail(uplink, viewer, http.StatusNotFound)
	readCatalog("snmp_interface", viewer, 0)
	if empty := readDetail(deviceID, viewer, http.StatusOK); empty.RelationshipTotal != 1 || empty.Relationships[0].Kind != "observes_snmp_device" {
		t.Fatalf("empty SNMP collection did not retire the ports: %+v", empty)
	}
}
