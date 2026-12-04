package grpc

import (
	"context"
	"log"
	"net"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/telemetry"
	"google.golang.org/grpc"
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

// ReportInventory implements AgentService.ReportInventory
func (s *Server) ReportInventory(ctx context.Context, req *pb.InventoryReport) (*pb.InventoryResponse, error) {
	log.Printf("Inventory report from agent %s", req.AgentId)
	
	// TODO: Store inventory in database
	
	return &pb.InventoryResponse{
		Status:  "ok",
		Message: "Inventory received",
	}, nil
}
