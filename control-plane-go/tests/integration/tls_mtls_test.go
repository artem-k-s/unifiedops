package integration

import (
	"context"
	"crypto/tls"
	"errors"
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

type observedServerCredentials struct {
	credentials.TransportCredentials
	handshakeResult chan<- error
}

func (c observedServerCredentials) ServerHandshake(rawConn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	conn, authInfo, err := c.TransportCredentials.ServerHandshake(rawConn)
	select {
	case c.handshakeResult <- err:
	default:
	}
	return conn, authInfo, err
}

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
		{"trusted client", trustedClient, codes.Unauthenticated},
		{"no client certificate", withoutClientCert, codes.Unavailable},
		{"untrusted client certificate", withUntrustedCert, codes.Unavailable},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			handshakeResult := make(chan error, 1)
			serverCreds := observedServerCredentials{credentials.NewTLS(serverTLS), handshakeResult}
			server := agentgrpc.NewServerWithTLS(nil, nil, grpc.Creds(serverCreds))
			t.Cleanup(server.GracefulStop)
			go func() { _ = server.Serve(listener) }()

			conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(testCase.tls)))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err = pb.NewAgentServiceClient(conn).Register(ctx, &pb.RegisterRequest{})
			if got := status.Code(err); got != testCase.code {
				t.Fatalf("Register status = %v, want %v (%v)", got, testCase.code, err)
			}
			if testCase.code == codes.Unauthenticated {
				if status.Convert(err).Message() != "An organization API key is required" {
					t.Fatalf("Trusted client did not reach enrollment authentication: %v", err)
				}
				return
			}

			// The RPC can see a closed socket before it receives the TLS alert.
			select {
			case err := <-handshakeResult:
				if testCase.tls.GetClientCertificate != nil {
					var verifyErr *tls.CertificateVerificationError
					if !errors.As(err, &verifyErr) {
						t.Fatalf("Expected server to reject the untrusted certificate, got %v", err)
					}
				} else if err == nil || !strings.Contains(err.Error(), "client didn't provide a certificate") {
					t.Fatalf("Expected server to reject the missing certificate, got %v", err)
				}
			case <-ctx.Done():
				t.Fatal("No server TLS handshake result")
			}
		})
	}
}
