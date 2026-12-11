package grpc

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"os"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const serviceRestartDomain = "unifiedops/service-job/v1\x00"

// ConfigureServiceRestartSigning loads the signing key before the server starts.
func (s *Server) ConfigureServiceRestartSigning(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return errors.New("service restart signing key must be a private regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil {
		return err
	}
	block, rest := pem.Decode(data)
	if len(data) > 4096 || block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("expected a single PKCS#8 private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return errors.New("invalid PKCS#8 private key")
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return errors.New("expected an Ed25519 private key")
	}
	s.serviceRestartSigningKey = key
	return nil
}

// Field order is part of the signed v1 payload verified by the agent.
type serviceRestartJob struct {
	Version        int       `json:"version"`
	Operation      string    `json:"operation"`
	ID             uuid.UUID `json:"id"`
	TenantID       uuid.UUID `json:"tenant_id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	AgentID        uuid.UUID `json:"agent_id"`
	AgentKeySHA256 string    `json:"agent_key_sha256"`
	Unit           string    `json:"unit"`
	RequestedBy    uuid.UUID `json:"requested_by"`
	ApprovedBy     uuid.UUID `json:"approved_by"`
	ApprovedAt     time.Time `json:"approved_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type restartPeer struct {
	agent, tenant, organization uuid.UUID
	fingerprint                 string
}

func (s *Server) beginServiceRestart(ctx context.Context, agentID string) (pgx.Tx, restartPeer, error) {
	var target restartPeer
	keyHash, fingerprint, err := enrollmentIdentity(ctx)
	if err != nil {
		return nil, target, err
	}
	if len(s.serviceRestartSigningKey) != ed25519.PrivateKeySize {
		return nil, target, status.Error(codes.FailedPrecondition, "Service restart delivery is disabled")
	}
	target.agent, err = uuid.Parse(agentID)
	if err != nil || target.agent == uuid.Nil {
		return nil, target, status.Error(codes.InvalidArgument, "Invalid agent ID")
	}
	target.fingerprint = fingerprint
	tx, err := s.db.Pool.Begin(ctx)
	if err != nil {
		return nil, target, serviceRestartInternal(err)
	}
	err = tx.QueryRow(ctx, `
		WITH scope AS (`+activeEnrollmentScope+`)
		SELECT a.tenant_id, a.organization_id
		FROM agents a JOIN scope ON a.tenant_id = scope.tenant_id AND a.organization_id = scope.organization_id
		JOIN organizations o ON o.id = a.organization_id AND o.tenant_id = a.tenant_id
		WHERE a.id = $2 AND a.enrollment_public_key_sha256 = $3
			AND a.status = 'active' AND lower(a.platform) = 'linux' AND o.status = 'active'
		FOR SHARE OF a, o
	`, keyHash, target.agent, fingerprint).Scan(&target.tenant, &target.organization)
	if err == nil {
		return tx, target, nil
	}
	_ = tx.Rollback(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, target, status.Error(codes.PermissionDenied, "Service restart is not permitted")
	}
	return nil, target, serviceRestartInternal(err)
}

func (s *Server) ClaimServiceRestart(ctx context.Context, req *pb.ClaimServiceRestartRequest) (*pb.SignedServiceRestart, error) {
	tx, target, err := s.beginServiceRestart(ctx, req.GetAgentId())
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	job := serviceRestartJob{
		Version: 1, Operation: "service.restart", AgentID: target.agent, TenantID: target.tenant,
		OrganizationID: target.organization, AgentKeySHA256: target.fingerprint,
	}
	err = tx.QueryRow(ctx, `
		SELECT r.id, r.unit, r.requested_by, r.approved_by, r.approved_at, r.expires_at
		FROM service_restart_requests r
		JOIN users requester ON requester.id = r.requested_by AND requester.tenant_id = r.tenant_id
		JOIN users approver ON approver.id = r.approved_by AND approver.tenant_id = r.tenant_id
		JOIN agent_inventory i ON i.agent_id = r.agent_id AND i.tenant_id = r.tenant_id AND i.organization_id = r.organization_id
		WHERE r.agent_id = $1 AND r.tenant_id = $2 AND r.organization_id = $3 AND r.agent_key_sha256 = $4
			AND r.delivered_at IS NULL AND r.expires_at > statement_timestamp()
			AND requester.role = 'admin' AND requester.status = 'active'
			AND approver.role = 'admin' AND approver.status = 'active'
			AND i.collected_at > statement_timestamp() - interval '15 minutes'
			AND EXISTS (
				SELECT 1 FROM jsonb_array_elements(CASE jsonb_typeof(i.report #> '{service_inventory,services}')
					WHEN 'array' THEN i.report #> '{service_inventory,services}' ELSE '[]' END) AS entries(service)
				WHERE service->>'type' = 'systemd' AND service->>'name' = r.unit
			)
		ORDER BY r.approved_at, r.id
		LIMIT 1
		FOR UPDATE OF r SKIP LOCKED
		FOR SHARE OF requester, approver, i
	`, target.agent, target.tenant, target.organization, target.fingerprint).
		Scan(&job.ID, &job.Unit, &job.RequestedBy, &job.ApprovedBy, &job.ApprovedAt, &job.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return &pb.SignedServiceRestart{}, nil
	}
	if err != nil {
		return nil, serviceRestartInternal(err)
	}
	job.ApprovedAt, job.ExpiresAt = job.ApprovedAt.UTC(), job.ExpiresAt.UTC()
	payload, err := json.Marshal(job)
	if err != nil {
		return nil, serviceRestartInternal(err)
	}
	signature := ed25519.Sign(s.serviceRestartSigningKey, append([]byte(serviceRestartDomain), payload...))
	tag, err := tx.Exec(ctx, `
		UPDATE service_restart_requests SET delivered_at = statement_timestamp()
		WHERE id = $1 AND delivered_at IS NULL AND expires_at > statement_timestamp()
	`, job.ID)
	if err != nil {
		return nil, serviceRestartInternal(err)
	}
	if tag.RowsAffected() == 0 {
		return &pb.SignedServiceRestart{}, nil
	}
	if err := auditServiceRestart(ctx, tx, target, job.ID, "deliver_restart", "success"); err != nil {
		return nil, serviceRestartInternal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, serviceRestartInternal(err)
	}
	return &pb.SignedServiceRestart{Payload: payload, Signature: signature}, nil
}

func (s *Server) ReportServiceRestart(ctx context.Context, req *pb.ReportServiceRestartRequest) (*pb.ReportServiceRestartResponse, error) {
	tx, target, err := s.beginServiceRestart(ctx, req.GetAgentId())
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	jobID, err := uuid.Parse(req.GetJobId())
	if err != nil || jobID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid service restart job ID")
	}
	var outcome string
	switch req.GetOutcome() {
	case pb.ServiceRestartOutcome_SERVICE_RESTART_OUTCOME_SUCCEEDED:
		outcome = "succeeded"
	case pb.ServiceRestartOutcome_SERVICE_RESTART_OUTCOME_FAILED:
		outcome = "failed"
	case pb.ServiceRestartOutcome_SERVICE_RESTART_OUTCOME_UNKNOWN:
		outcome = "unknown"
	default:
		return nil, status.Error(codes.InvalidArgument, "Invalid service restart outcome")
	}

	var previous *string
	err = tx.QueryRow(ctx, `
		SELECT outcome FROM service_restart_requests
		WHERE id = $1 AND agent_id = $2 AND tenant_id = $3 AND organization_id = $4 AND agent_key_sha256 = $5
			AND delivered_at IS NOT NULL AND expires_at + interval '5 minutes' > statement_timestamp()
		FOR UPDATE
	`, jobID, target.agent, target.tenant, target.organization, target.fingerprint).Scan(&previous)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "Delivered restart job is not available")
	}
	if err != nil {
		return nil, serviceRestartInternal(err)
	}
	if previous != nil {
		if *previous == outcome {
			return &pb.ReportServiceRestartResponse{}, nil
		}
		return nil, status.Error(codes.AlreadyExists, "Service restart result already recorded")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE service_restart_requests SET outcome = $2, completed_at = statement_timestamp() WHERE id = $1
	`, jobID, outcome); err != nil {
		return nil, serviceRestartInternal(err)
	}
	if err := auditServiceRestart(ctx, tx, target, jobID, "report_restart", outcome); err != nil {
		return nil, serviceRestartInternal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, serviceRestartInternal(err)
	}
	return &pb.ReportServiceRestartResponse{}, nil
}

func auditServiceRestart(ctx context.Context, tx pgx.Tx, target restartPeer, jobID uuid.UUID, action, result string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO audit_log (event_type, actor, resource_type, resource_id, action, status, agent_id, tenant_id, request_id)
		VALUES ('service_control', $1::uuid::text, 'service_restart_request', $2::uuid::text,
			$3, $4, $1, $5, $2::uuid::text)
	`, target.agent, jobID, action, result, target.tenant)
	return err
}

func serviceRestartInternal(err error) error {
	log.Printf("Service restart delivery: %v", err)
	return status.Error(codes.Internal, "Failed to process service restart")
}
