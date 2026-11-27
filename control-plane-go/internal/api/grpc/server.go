package grpc

import (
	"context"
	"log"
	"net"
	"strings"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/telemetry"
	"google.golang.org/grpc"
	"google.golang.org/grpc/peer"
	"google.golang.org/protobuf/types/known/timestamppb"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
)

type Server struct {
	pb.UnimplementedAgentServiceServer
	db         *database.Database
	grpcServer *grpc.Server
	telemetry  *telemetry.Telemetry
}

func NewServer(db *database.Database) *Server {
	grpcServer := grpc.NewServer()
	
	server := &Server{
		db:         db,
		grpcServer: grpcServer,
	}

	// Register service
	pb.RegisterAgentServiceServer(grpcServer, server)

	return server
}

func NewServerWithTelemetry(db *database.Database, otel *telemetry.Telemetry) *Server {
	var opts []grpc.ServerOption
	
	// Add OpenTelemetry interceptors if enabled
	if otel != nil {
		opts = append(opts,
			grpc.StatsHandler(otelgrpc.NewServerHandler()),
		)
	}
	
	grpcServer := grpc.NewServer(opts...)
	
	server := &Server{
		db:         db,
		grpcServer: grpcServer,
		telemetry:  otel,
	}

	// Register service
	pb.RegisterAgentServiceServer(grpcServer, server)

	return server
}

// NewServerWithTLS creates a new gRPC server with TLS/mTLS support
func NewServerWithTLS(db *database.Database, otel *telemetry.Telemetry, tlsConfig interface{}) *Server {
	var opts []grpc.ServerOption
	
	// Add TLS credentials if provided
	if tlsConfig != nil {
		// tlsConfig is passed as interface{} to avoid import cycle
		// It will be converted to credentials.TransportCredentials in main.go
		opts = append(opts, tlsConfig.(grpc.ServerOption))
	}
	
	// Add OpenTelemetry interceptors if enabled
	if otel != nil {
		opts = append(opts,
			grpc.StatsHandler(otelgrpc.NewServerHandler()),
		)
	}
	
	grpcServer := grpc.NewServer(opts...)
	
	server := &Server{
		db:         db,
		grpcServer: grpcServer,
		telemetry:  otel,
	}

	// Register service
	pb.RegisterAgentServiceServer(grpcServer, server)

	return server
}

func (s *Server) Serve(lis net.Listener) error {
	return s.grpcServer.Serve(lis)
}

func (s *Server) GracefulStop() {
	s.grpcServer.GracefulStop()
}

// Register implements AgentService.Register
func (s *Server) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	log.Printf("Agent registration: hostname=%s, platform=%s", req.Hostname, req.Platform)
	
	// Extract IP address from gRPC peer context
	var clientIP string
	if p, ok := peer.FromContext(ctx); ok {
		if addr, ok := p.Addr.(*net.TCPAddr); ok {
			clientIP = addr.IP.String()
		} else {
			// Fallback: parse string address
			addrStr := p.Addr.String()
			if idx := strings.LastIndex(addrStr, ":"); idx > 0 {
				clientIP = addrStr[:idx]
			}
		}
	}
	
	// Trace registration if telemetry enabled
	if s.telemetry != nil {
		_, span := s.telemetry.StartSpan(ctx, "grpc.agent.register")
		defer span.End()
	}

	
	// Check if agent already exists
	query := "SELECT id, status FROM agents WHERE hostname = $1"
	var existingID string
	var existingStatus string
	err := s.db.Pool.QueryRow(ctx, query, req.Hostname).Scan(&existingID, &existingStatus)
	
	if err == nil {
		// Agent exists
		// Update IP address if we have one
		if clientIP != "" {
			_, _ = s.db.Pool.Exec(ctx, "UPDATE agents SET ip_address = $1 WHERE id = $2", clientIP, existingID)
		}
		
		return &pb.RegisterResponse{
			AgentId: existingID,
			Status:  existingStatus,
			Message: "Agent already registered",
			ServerConfig: &pb.ServerConfig{
				HeartbeatIntervalSeconds: 30,
			},
		}, nil
	}
	
	// Create new agent
	agentID := uuid.New().String()
	
	// Handle IP address - PostgreSQL INET type cannot accept empty string
	// Use NULL if no valid IP provided
	var ipAddress interface{}
	if clientIP != "" {
		ipAddress = clientIP
	} else {
		ipAddress = nil
	}
	
	insertQuery := `
		INSERT INTO agents (id, tenant_id, organization_id, hostname, ip_address, platform, 
			architecture, os_name, os_version, agent_version, cpu_count, 
			memory_total, status, csr)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'pending', $13)
	`
	
	// TEMPORARY Phase 0: Use fixed default tenant and organization
	// TODO Phase 1: Extract from enrollment token or mTLS certificate
	defaultTenantID := "00000000-0000-0000-0000-000000000001"
	defaultOrgID := "11111111-1111-1111-1111-111111111111" // Using existing organization from DB
	
	_, err = s.db.Pool.Exec(ctx, insertQuery,
		agentID,
		defaultTenantID,
		defaultOrgID, // organization_id
		req.Hostname,
		ipAddress, // IP extracted from gRPC peer context
		req.Platform,
		req.Architecture,
		req.OsName,
		req.OsVersion,
		req.AgentVersion,
		req.CpuCount,
		req.MemoryTotal,
		req.Csr,
	)
	
	if err != nil {
		log.Printf("Failed to insert agent: %v", err)
		return nil, err
	}
	
	// Log registration event
	_ = s.db.LogAgentActivity(ctx, agentID, "registered", "Agent registered and waiting for approval", nil)
	
	log.Printf("Agent registered: %s (status: pending)", agentID)
	
	return &pb.RegisterResponse{
		AgentId: agentID,
		Status:  "pending",
		Message: "Agent registered successfully. Waiting for approval.",
		ServerConfig: &pb.ServerConfig{
			HeartbeatIntervalSeconds: 30,
		},
	}, nil
}

// Heartbeat implements AgentService.Heartbeat
func (s *Server) Heartbeat(ctx context.Context, req *pb.HeartbeatRequest) (*pb.HeartbeatResponse, error) {
	// Check previous status
	var lastHeartbeat *time.Time
	var currentStatus string
	checkQuery := "SELECT last_heartbeat, status FROM agents WHERE id = $1"
	err := s.db.Pool.QueryRow(ctx, checkQuery, req.AgentId).Scan(&lastHeartbeat, &currentStatus)
	
	wasOffline := false
	if err == nil && lastHeartbeat != nil {
		// Agent was offline if last heartbeat > 2 minutes ago
		if time.Since(*lastHeartbeat) > 2*time.Minute {
			wasOffline = true
		}
	}
	
	// Update last_heartbeat
	updateQuery := "UPDATE agents SET last_heartbeat = NOW() WHERE id = $1"
	_, err = s.db.Pool.Exec(ctx, updateQuery, req.AgentId)
	
	if err != nil {
		log.Printf("Failed to update heartbeat for %s: %v", req.AgentId, err)
		return nil, err
	}
	
	// Log reconnection if agent was offline
	if wasOffline {
		_ = s.db.LogAgentActivity(ctx, req.AgentId, "reconnected", "Agent reconnected after being offline", nil)
	}
	
	return &pb.HeartbeatResponse{
		Status:     "ok",
		ServerTime: timestamppb.Now(),
	}, nil
}

// ReportInventory implements AgentService.ReportInventory
func (s *Server) ReportInventory(ctx context.Context, req *pb.InventoryReport) (*pb.InventoryResponse, error) {
	log.Printf("Inventory report from agent %s", req.AgentId)
	
	// TODO: Store inventory in database
	
	return &pb.InventoryResponse{
		Status:  "ok",
		Message: "Inventory received",
	}, nil
}
