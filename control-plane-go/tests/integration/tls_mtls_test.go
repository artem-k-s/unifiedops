package integration

import (
	"context"
	"crypto/tls"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	agentgrpc "github.com/ai-devops/control-plane/internal/api/grpc"
	"github.com/ai-devops/control-plane/internal/tlsconfig"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

func TestGRPCWithMTLS(t *testing.T) {
	certPath := func(name string) string {
		return filepath.Join("..", "..", "testdata", "certs", name)
	}
	serverTLS, err := tlsconfig.ServerConfig(certPath("server/server.pem"), certPath("server/server-key.pem"), certPath("ca/ca.pem"))
	if err != nil {
		t.Fatalf("Load test server certificates: %v", err)
	}
	trustedClient, err := tlsconfig.ClientConfig(certPath("client/client.pem"), certPath("client/client-key.pem"), certPath("ca/ca.pem"))
	if err != nil {
		t.Fatalf("Load trusted test client certificate: %v", err)
	}
	untrustedCert, err := tls.LoadX509KeyPair(certPath("client/invalid.pem"), certPath("client/invalid-key.pem"))
	if err != nil {
		t.Fatalf("Load untrusted test client certificate: %v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := agentgrpc.NewServerWithTLS(nil, nil, grpc.Creds(credentials.NewTLS(serverTLS)))
	t.Cleanup(server.GracefulStop)
	go func() { _ = server.Serve(listener) }()

	withoutClientCert := trustedClient.Clone()
	withoutClientCert.Certificates = nil
	withUntrustedCert := withoutClientCert.Clone()
	withUntrustedCert.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		return &untrustedCert, nil
	}

	testCases := []struct {
		name string
		tls  *tls.Config
		code codes.Code
	}{
		{"trusted client", trustedClient, codes.OK},
		{"no client certificate", withoutClientCert, codes.Unavailable},
		{"untrusted client certificate", withUntrustedCert, codes.Unavailable},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(testCase.tls)))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			response, err := pb.NewAgentServiceClient(conn).ReportInventory(ctx, &pb.InventoryReport{AgentId: "mtls-test"})
			if got := status.Code(err); got != testCase.code {
				t.Fatalf("ReportInventory status = %v, want %v (%v)", got, testCase.code, err)
			}
			if testCase.code == codes.OK {
				if response.GetStatus() != "ok" {
					t.Fatalf("ReportInventory returned %q", response.GetStatus())
				}
			} else if !strings.Contains(err.Error(), "certificate") {
				t.Fatalf("Expected certificate rejection, got %v", err)
			}
		})
	}
}
