package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"os"
	"time"

	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

type GRPCClient struct {
	conn   *grpc.ClientConn
	client agentv1.AgentServiceClient
}

// NewGRPCClient creates a new gRPC client
// Deprecated: Use NewGRPCClientWithMTLS for production
func NewGRPCClient(serverAddr string, useTLS bool) (*GRPCClient, error) {
	var opts []grpc.DialOption

	if useTLS {
		// TODO: Add mTLS with client certificate
		tlsConfig := &tls.Config{
			InsecureSkipVerify: true, // For development
		}
		creds := credentials.NewTLS(tlsConfig)
		opts = append(opts, grpc.WithTransportCredentials(creds))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	conn, err := grpc.Dial(serverAddr, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect: %w", err)
	}

	client := agentv1.NewAgentServiceClient(conn)

	return &GRPCClient{
		conn:   conn,
		client: client,
	}, nil
}

// NewGRPCClientWithMTLS creates a new gRPC client with mTLS support
func NewGRPCClientWithMTLS(serverAddr, certFile, keyFile, caFile string) (*GRPCClient, error) {
	// Load client certificate and key
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load client certificate: %w", err)
	}

	// Load CA certificate for server verification
	caCert, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read CA certificate: %w", err)
	}

	caCertPool := x509.NewCertPool()
	if !caCertPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to parse CA certificate")
	}

	// TLS 1.3 configuration with mTLS
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      caCertPool,
		MinVersion:   tls.VersionTLS13,
	}

	creds := credentials.NewTLS(tlsConfig)

	conn, err := grpc.Dial(serverAddr, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("failed to connect: %w", err)
	}

	client := agentv1.NewAgentServiceClient(conn)

	return &GRPCClient{
		conn:   conn,
		client: client,
	}, nil
}

func (c *GRPCClient) Close() error {
	return c.conn.Close()
}

func (c *GRPCClient) Register(ctx context.Context, req *agentv1.RegisterRequest) (*agentv1.RegisterResponse, error) {
	return c.client.Register(ctx, req)
}

func (c *GRPCClient) Heartbeat(ctx context.Context, req *agentv1.HeartbeatRequest) (*agentv1.HeartbeatResponse, error) {
	return c.client.Heartbeat(ctx, req)
}

func (c *GRPCClient) ReportInventory(ctx context.Context, req *agentv1.InventoryReport) (*agentv1.InventoryResponse, error) {
	return c.client.ReportInventory(ctx, req)
}

func (c *GRPCClient) StartHeartbeatLoop(agentID string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		
		req := &agentv1.HeartbeatRequest{
			AgentId: agentID,
			Status:  "healthy",
		}

		resp, err := c.Heartbeat(ctx, req)
		if err != nil {
			log.Printf("Heartbeat failed: %v", err)
		} else {
			log.Printf("Heartbeat OK: %s", resp.Status)
		}

		cancel()
	}
}

