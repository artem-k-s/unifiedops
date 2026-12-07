package grpc

import (
	"context"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

func (s *Server) ReportInventory(ctx context.Context, req *pb.InventoryReport) (*pb.InventoryResponse, error) {
	apiKeyHash, publicKeyHash, err := enrollmentIdentity(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetAgentId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid agent ID")
	}
	collectedAt := req.GetCollectedAt()
	if !collectedAt.IsValid() || collectedAt.AsTime().After(time.Now().Add(5*time.Minute)) {
		return nil, status.Error(codes.InvalidArgument, "Invalid inventory collection time")
	}
	if req.GetHardware() == nil && req.GetOperatingSystem() == nil && req.GetServiceInventory() == nil &&
		req.GetPackageInventory() == nil && req.GetDockerInventory() == nil && req.GetNetworkInventory() == nil && req.GetVmwareInventory() == nil && req.GetSnmpInventory() == nil {
		return nil, status.Error(codes.InvalidArgument, "Inventory report is empty")
	}
	if docker := req.GetDockerInventory(); docker != nil && docker.GetEngine().GetVersion() == "" {
		return nil, status.Error(codes.InvalidArgument, "Docker engine version is required")
	}
	if err := validateVMwareInventory(req.GetVmwareInventory()); err != nil {
		return nil, err
	}
	if err := validateSNMPInventory(req.GetSnmpInventory()); err != nil {
		return nil, err
	}
	report, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(req)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid inventory report")
	}

	query := `
		WITH scope AS (` + activeEnrollmentScope + `), target AS (
			SELECT a.id, a.tenant_id, a.organization_id
			FROM agents a JOIN scope s
				ON a.tenant_id = s.tenant_id AND a.organization_id = s.organization_id
			WHERE a.id = $2 AND a.enrollment_public_key_sha256 = $3
			FOR SHARE OF a
		), saved AS (
			INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, report)
			SELECT id, tenant_id, organization_id, $4, $5 FROM target
			ON CONFLICT (agent_id) DO UPDATE SET
				tenant_id = EXCLUDED.tenant_id, organization_id = EXCLUDED.organization_id,
				collected_at = EXCLUDED.collected_at, received_at = NOW(), report = EXCLUDED.report
			WHERE agent_inventory.collected_at < EXCLUDED.collected_at
			   OR (agent_inventory.tenant_id, agent_inventory.organization_id)
			      <> (EXCLUDED.tenant_id, EXCLUDED.organization_id)
			RETURNING agent_id
		)
		SELECT EXISTS (SELECT 1 FROM target), EXISTS (SELECT 1 FROM saved)
	`
	var authorized, saved bool
	err = s.db.Pool.QueryRow(ctx, query, apiKeyHash, id.String(), publicKeyHash, collectedAt.AsTime(), report).Scan(&authorized, &saved)
	if err != nil {
		return nil, status.Error(codes.Internal, "Failed to save inventory")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "Inventory reporting is not permitted")
	}
	s.recordEnrollmentKeyUse(ctx, apiKeyHash)
	message := "Inventory is already current"
	if saved {
		message = "Inventory saved"
	}
	return &pb.InventoryResponse{Status: "ok", Message: message}, nil
}
