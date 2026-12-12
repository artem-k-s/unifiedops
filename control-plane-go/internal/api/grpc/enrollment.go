package grpc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"strings"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const enrollmentKeyHeader = "x-agent-api-key"

func enrollmentIdentity(ctx context.Context) (apiKeyHash []byte, publicKeyHash string, err error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, "", status.Error(codes.Unauthenticated, "A verified client certificate is required")
	}
	tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(tlsInfo.State.VerifiedChains) == 0 || len(tlsInfo.State.VerifiedChains[0]) == 0 {
		return nil, "", status.Error(codes.Unauthenticated, "A verified client certificate is required")
	}
	// A gRPC connection can outlive the chain verified at the TLS handshake.
	now := time.Now()
	for _, cert := range tlsInfo.State.VerifiedChains[0] {
		if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
			return nil, "", status.Error(codes.Unauthenticated, "Client certificate chain is outside its validity period")
		}
	}
	keys := metadata.ValueFromIncomingContext(ctx, enrollmentKeyHeader)
	if len(keys) != 1 || keys[0] == "" || len(keys[0]) > 255 {
		return nil, "", status.Error(codes.Unauthenticated, "An organization API key is required")
	}
	digest := sha256.Sum256(tlsInfo.State.VerifiedChains[0][0].RawSubjectPublicKeyInfo)
	keyDigest := sha256.Sum256([]byte(keys[0]))
	return keyDigest[:], hex.EncodeToString(digest[:]), nil
}

// Lock the key until the statement completes so revocation and agent updates
// are ordered. The organization must belong to the same tenant as the key.
const activeEnrollmentScope = `
	SELECT k.tenant_id, k.organization_id
	FROM api_keys k JOIN organizations o ON o.id = k.organization_id AND o.tenant_id = k.tenant_id
	WHERE k.key_hash = $1 AND k.status = 'active' AND (k.expires_at IS NULL OR k.expires_at > NOW())
	FOR SHARE OF k, o
`

func (s *Server) recordEnrollmentKeyUse(ctx context.Context, keyHash []byte) {
	_, err := s.db.Pool.Exec(ctx, `
		UPDATE api_keys SET last_used_at = NOW()
		WHERE key_hash = $1 AND status = 'active'
		  AND (last_used_at IS NULL OR last_used_at < NOW() - INTERVAL '5 minutes')
	`, keyHash)
	if err != nil {
		log.Print("Failed to record agent key usage")
	}
}

func (s *Server) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	apiKeyHash, publicKeyHash, err := enrollmentIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if s.telemetry != nil {
		traceCtx, span := s.telemetry.StartSpan(ctx, "grpc.agent.register")
		defer span.End()
		ctx = traceCtx
	}
	hostname := strings.TrimSpace(req.GetHostname())
	if hostname == "" || req.GetPlatform() == "" {
		return nil, status.Error(codes.InvalidArgument, "Hostname and platform are required")
	}
	p, _ := peer.FromContext(ctx)
	var clientIP *string
	if addr, ok := p.Addr.(*net.TCPAddr); ok && addr.IP != nil {
		ip := addr.IP.String()
		clientIP = &ip
	}

	// The same public key may retry enrollment only within its original scope.
	// Keep the assigned hostname and status on re-registration.
	newID := uuid.NewString()
	var id, agentStatus string
	query := `
		WITH scope AS (` + activeEnrollmentScope + `)
		INSERT INTO agents (id, tenant_id, organization_id, enrollment_public_key_sha256, hostname,
			ip_address, platform, architecture, os_name, os_version, agent_version, cpu_count,
			memory_total, csr, status)
		SELECT $2, tenant_id, organization_id, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'pending'
		FROM scope
		ON CONFLICT (enrollment_public_key_sha256) DO UPDATE
		SET ip_address = COALESCE(EXCLUDED.ip_address, agents.ip_address)
		WHERE agents.tenant_id = EXCLUDED.tenant_id AND agents.organization_id = EXCLUDED.organization_id
		RETURNING id, status
	`
	err = s.db.Pool.QueryRow(ctx, query, apiKeyHash, newID, publicKeyHash, hostname, clientIP,
		req.GetPlatform(), req.GetArchitecture(), req.GetOsName(), req.GetOsVersion(),
		req.GetAgentVersion(), req.GetCpuCount(), req.GetMemoryTotal(), req.GetCsr()).Scan(&id, &agentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.PermissionDenied, "Enrollment is not permitted")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "Failed to register agent")
	}
	s.recordEnrollmentKeyUse(ctx, apiKeyHash)

	message := "Agent already registered"
	if id == newID {
		if err := s.db.LogAgentActivity(ctx, id, "registered", "Agent registered and waiting for approval", nil); err != nil {
			log.Printf("Failed to record registration for agent %s", id)
		}
		message = "Agent registered successfully. Waiting for approval."
	}
	return &pb.RegisterResponse{
		AgentId: id, Status: agentStatus, Message: message,
		ServerConfig: &pb.ServerConfig{HeartbeatIntervalSeconds: 30},
	}, nil
}

func (s *Server) Heartbeat(ctx context.Context, req *pb.HeartbeatRequest) (*pb.HeartbeatResponse, error) {
	apiKeyHash, publicKeyHash, err := enrollmentIdentity(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetAgentId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid agent ID")
	}

	var wasOffline bool
	query := `
		WITH scope AS (` + activeEnrollmentScope + `), target AS (
			SELECT a.id, COALESCE(a.last_heartbeat < NOW() - INTERVAL '2 minutes', false) AS was_offline
			FROM agents a JOIN scope s
				ON a.tenant_id = s.tenant_id AND a.organization_id = s.organization_id
			WHERE a.id = $2 AND a.enrollment_public_key_sha256 = $3
			FOR UPDATE OF a
		)
		UPDATE agents a SET last_heartbeat = NOW()
		FROM target WHERE a.id = target.id
		RETURNING target.was_offline
	`
	err = s.db.Pool.QueryRow(ctx, query, apiKeyHash, id.String(), publicKeyHash).Scan(&wasOffline)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.PermissionDenied, "Heartbeat is not permitted")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "Failed to update heartbeat")
	}
	s.recordEnrollmentKeyUse(ctx, apiKeyHash)
	if wasOffline {
		if err := s.db.LogAgentActivity(ctx, id.String(), "reconnected", "Agent reconnected after being offline", nil); err != nil {
			log.Printf("Failed to record reconnection for agent %s", id)
		}
	}
	return &pb.HeartbeatResponse{Status: "ok", ServerTime: timestamppb.Now()}, nil
}
