package integration

import (
	"context"
	"crypto/tls"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/tlsconfig"
	pb "github.com/ai-devops/control-plane/api/proto"
	grpcServer "github.com/ai-devops/control-plane/internal/api/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	testDataDir = "../../control-plane-go/testdata/certs"
	caCert      = filepath.Join(testDataDir, "ca/ca.pem")
	serverCert  = filepath.Join(testDataDir, "server/server.pem")
	serverKey   = filepath.Join(testDataDir, "server/server-key.pem")
	clientCert  = filepath.Join(testDataDir, "client/client.pem")
	clientKey   = filepath.Join(testDataDir, "client/client-key.pem")
	invalidCert = filepath.Join(testDataDir, "client/invalid.pem")
	invalidKey  = filepath.Join(testDataDir, "client/invalid-key.pem")
)

// startTestGRPCServer starts a gRPC server with mTLS for testing
func startTestGRPCServer(t *testing.T, useMTLS bool) (string, func()) {
	t.Helper()

	// Use test database
	db, err := database.NewDatabase("postgresql://aidevops:aidevops_pass_123@localhost:5434/aidevops_test")
	if err != nil {
		t.Skipf("Skipping integration test: database not available: %v", err)
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0") // random port
	if err != nil {
		t.Fatalf("Failed to listen: %v", err)
	}

	var server *grpcServer.Server
	
	if useMTLS {
		// mTLS configuration
		tlsConf, err := tlsconfig.ServerConfig(serverCert, serverKey, caCert)
		if err != nil {
			t.Fatalf("Failed to load mTLS config: %v", err)
		}
		
		creds := credentials.NewTLS(tlsConf)
		server = grpcServer.NewServerWithTLS(db, nil, grpc.Creds(creds))
	} else {
		server = grpcServer.NewServerWithTelemetry(db, nil)
	}

	go func() {
		server.Serve(lis)
	}()

	cleanup := func() {
		server.GracefulStop()
		db.Close()
	}

	return lis.Addr().String(), cleanup
}

func TestGRPCWithMTLS_ValidClient(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	addr, cleanup := startTestGRPCServer(t, true)
	defer cleanup()

	// Load client certificate (valid, signed by our CA)
	clientTLSConfig, err := tlsconfig.ClientConfig(clientCert, clientKey, caCert)
	if err != nil {
		t.Fatalf("Failed to load client config: %v", err)
	}

	creds := credentials.NewTLS(clientTLSConfig)
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(creds))
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	client := pb.NewAgentServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req := &pb.RegisterRequest{
		Hostname:     "test-agent",
		Platform:     "linux",
		Architecture: "amd64",
		AgentVersion: "1.0.0-test",
	}

	resp, err := client.Register(ctx, req)
	if err != nil {
		t.Fatalf("Register failed with valid client cert: %v", err)
	}

	if resp.AgentId == "" {
		t.Error("Expected AgentId, got empty string")
	}

	t.Logf("✅ Valid client certificate accepted, AgentId: %s", resp.AgentId)
}

func TestGRPCWithMTLS_NoClientCert(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	addr, cleanup := startTestGRPCServer(t, true)
	defer cleanup()

	// Try to connect WITHOUT client certificate (should fail)
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
	}

	creds := credentials.NewTLS(tlsConfig)
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(creds))
	if err != nil {
		t.Fatalf("Failed to dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewAgentServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req := &pb.RegisterRequest{
		Hostname:     "evil-agent",
		Platform:     "linux",
		Architecture: "amd64",
		AgentVersion: "1.0.0-evil",
	}

	_, err = client.Register(ctx, req)
	if err == nil {
		t.Fatal("Expected error when connecting without client certificate, got nil")
	}

	t.Logf("✅ Connection without client certificate rejected: %v", err)
}

func TestGRPCWithMTLS_InvalidClientCert(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	addr, cleanup := startTestGRPCServer(t, true)
	defer cleanup()

	// Load invalid client certificate (self-signed, NOT from our CA)
	clientTLSConfig, err := tlsconfig.ClientConfig(invalidCert, invalidKey, caCert)
	if err != nil {
		t.Fatalf("Failed to load invalid client config: %v", err)
	}

	creds := credentials.NewTLS(clientTLSConfig)
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(creds))
	if err != nil {
		t.Fatalf("Failed to dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewAgentServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req := &pb.RegisterRequest{
		Hostname:     "evil-agent-2",
		Platform:     "linux",
		Architecture: "amd64",
		AgentVersion: "1.0.0-evil",
	}

	_, err = client.Register(ctx, req)
	if err == nil {
		t.Fatal("Expected error with invalid client certificate, got nil")
	}

	t.Logf("✅ Invalid client certificate rejected: %v", err)
}

