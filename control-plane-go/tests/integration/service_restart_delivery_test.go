package integration

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	agentgrpc "github.com/ai-devops/control-plane/internal/api/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func configureServiceRestartSigner(t *testing.T, server *agentgrpc.Server) ed25519.PublicKey {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "signing.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := server.ConfigureServiceRestartSigning(file); err != nil {
		t.Fatal(err)
	}
	return public
}

func testServiceRestartDelivery(t *testing.T, env *TestEnvironment, client, otherClient pb.AgentServiceClient,
	ctx, wrongScope context.Context, agent, tenant, org string, public ed25519.PublicKey) {
	t.Helper()
	const unit = "test-restart.service"
	requester := env.CreateTestUser(t, tenant, "delivery-requester", "delivery-requester@example.test", "admin")
	approver := env.CreateTestUser(t, tenant, "delivery-approver", "delivery-approver@example.test", "admin")
	if _, err := env.DB.Pool.Exec(ctx, "UPDATE agents SET status = 'active' WHERE id = $1", agent); err != nil {
		t.Fatal(err)
	}
	var collectedAt time.Time
	if err := env.DB.Pool.QueryRow(ctx, `SELECT GREATEST(statement_timestamp(), collected_at + interval '1 second')
		FROM agent_inventory WHERE agent_id = $1`, agent).Scan(&collectedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ReportInventory(ctx, &pb.InventoryReport{
		AgentId: agent, CollectedAt: timestamppb.New(collectedAt),
		ServiceInventory: &pb.ServiceInventory{Services: []*pb.DiscoveredService{{Name: unit, Type: "systemd"}}},
	}); err != nil {
		t.Fatal(err)
	}
	job, err := env.DB.RequestServiceRestart(ctx, tenant, requester.ID, agent, unit)
	if err != nil {
		t.Fatal(err)
	}
	claim := &pb.ClaimServiceRestartRequest{AgentId: agent}
	empty, err := client.ClaimServiceRestart(ctx, claim)
	if err != nil || len(empty.GetPayload()) != 0 {
		t.Fatalf("unapproved request was delivered: %v", err)
	}
	if _, err := env.DB.ApproveServiceRestart(ctx, tenant, approver.ID, job.ID); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"wrong certificate":  func() error { _, err := otherClient.ClaimServiceRestart(ctx, claim); return err },
		"wrong organization": func() error { _, err := client.ClaimServiceRestart(wrongScope, claim); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); status.Code(err) != codes.PermissionDenied {
				t.Fatalf("got %v, want PermissionDenied", err)
			}
		})
	}
	report := &pb.ReportServiceRestartRequest{
		AgentId: agent, JobId: job.ID, Outcome: pb.ServiceRestartOutcome_SERVICE_RESTART_OUTCOME_SUCCEEDED,
	}
	if _, err := client.ReportServiceRestart(ctx, report); status.Code(err) != codes.NotFound {
		t.Fatalf("result before delivery: %v", err)
	}
	signed, err := client.ClaimServiceRestart(ctx, claim)
	if err != nil || !ed25519.Verify(public, append([]byte("unifiedops/service-job/v1\x00"), signed.GetPayload()...), signed.GetSignature()) {
		t.Fatalf("claim or signature verification failed: %v", err)
	}
	var payload struct {
		Version      int       `json:"version"`
		ID           string    `json:"id"`
		Agent        string    `json:"agent_id"`
		Tenant       string    `json:"tenant_id"`
		Organization string    `json:"organization_id"`
		Unit         string    `json:"unit"`
		Operation    string    `json:"operation"`
		RequestedBy  string    `json:"requested_by"`
		ApprovedBy   string    `json:"approved_by"`
		ApprovedAt   time.Time `json:"approved_at"`
		ExpiresAt    time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(signed.GetPayload(), &payload); err != nil || payload.Version != 1 ||
		payload.ID != job.ID || payload.Agent != agent || payload.Tenant != tenant || payload.Organization != org ||
		payload.Unit != unit || payload.Operation != "service.restart" || payload.RequestedBy != requester.ID ||
		payload.ApprovedBy != approver.ID || payload.ExpiresAt.Sub(payload.ApprovedAt) != 5*time.Minute {
		t.Fatalf("unexpected signed payload: %+v (%v)", payload, err)
	}
	empty, err = client.ClaimServiceRestart(ctx, claim)
	if err != nil || len(empty.GetPayload()) != 0 {
		t.Fatalf("delivered job was offered again: %v", err)
	}
	if _, err := otherClient.ReportServiceRestart(ctx, report); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("foreign certificate report: %v", err)
	}
	for range 2 {
		if _, err := client.ReportServiceRestart(ctx, report); err != nil {
			t.Fatal(err)
		}
	}
	report.Outcome = pb.ServiceRestartOutcome_SERVICE_RESTART_OUTCOME_FAILED
	if _, err := client.ReportServiceRestart(ctx, report); status.Code(err) != codes.AlreadyExists {
		t.Fatalf("conflicting retry: %v", err)
	}
	var delivered, reported int
	err = env.DB.Pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE action = 'deliver_restart'),
		       count(*) FILTER (WHERE action = 'report_restart' AND status = 'succeeded')
		FROM audit_log WHERE tenant_id = $1 AND request_id = $2 AND agent_id = $3
	`, tenant, job.ID, agent).Scan(&delivered, &reported)
	if err != nil || delivered != 1 || reported != 1 {
		t.Fatalf("delivery and result audit counts: %d %d (%v)", delivered, reported, err)
	}
}
