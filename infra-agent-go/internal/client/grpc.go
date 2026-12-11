package client

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"time"

	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type GRPCClient struct {
	conn                   *grpc.ClientConn
	client                 agentv1.AgentServiceClient
	certificateFingerprint string
}

type enrollmentCredentials string

func (key enrollmentCredentials) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{"x-agent-api-key": string(key)}, nil
}

func (enrollmentCredentials) RequireTransportSecurity() bool { return true }

// NewGRPCClientWithMTLS creates a new gRPC client with mTLS support
func NewGRPCClientWithMTLS(serverAddr, certFile, keyFile, caFile, apiKey string) (*GRPCClient, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("AGENT_API_KEY is required")
	}
	// Load client certificate and key
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load client certificate: %w", err)
	}

	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("failed to parse client certificate: %w", err)
	}
	digest := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)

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

	conn, err := grpc.Dial(serverAddr, grpc.WithTransportCredentials(creds), grpc.WithPerRPCCredentials(enrollmentCredentials(apiKey)))
	if err != nil {
		return nil, fmt.Errorf("failed to connect: %w", err)
	}

	client := agentv1.NewAgentServiceClient(conn)

	return &GRPCClient{
		conn:                   conn,
		client:                 client,
		certificateFingerprint: hex.EncodeToString(digest[:]),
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
