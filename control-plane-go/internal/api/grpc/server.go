package grpc

import (
	"crypto/ed25519"
	"net"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/telemetry"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
)

type Server struct {
	pb.UnimplementedAgentServiceServer
	db                       *database.Database
	grpcServer               *grpc.Server
	telemetry                *telemetry.Telemetry
	serviceRestartSigningKey ed25519.PrivateKey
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
