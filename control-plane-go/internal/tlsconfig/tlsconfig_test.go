package tlsconfig

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"testing"
)

// Test certificate paths
var (
	testDataDir   = "../../testdata/certs"
	caCert        = filepath.Join(testDataDir, "ca/ca.pem")
	serverCert    = filepath.Join(testDataDir, "server/server.pem")
	serverKey     = filepath.Join(testDataDir, "server/server-key.pem")
	clientCert    = filepath.Join(testDataDir, "client/client.pem")
	clientKey     = filepath.Join(testDataDir, "client/client-key.pem")
	invalidCert   = filepath.Join(testDataDir, "client/invalid.pem")
	invalidKey    = filepath.Join(testDataDir, "client/invalid-key.pem")
)

func TestMain(m *testing.M) {
	// Check if test certificates exist
	if _, err := os.Stat(caCert); os.IsNotExist(err) {
		panic("Test certificates not found. Run: cd testdata && bash generate-test-certs.sh")
	}
	
	os.Exit(m.Run())
}

func TestServerConfig(t *testing.T) {
	t.Run("valid certificates", func(t *testing.T) {
		config, err := ServerConfig(serverCert, serverKey, caCert)
		if err != nil {
			t.Fatalf("ServerConfig failed: %v", err)
		}
		
		// Verify TLS 1.3
		if config.MinVersion != tls.VersionTLS13 {
			t.Errorf("Expected TLS 1.3, got: %d", config.MinVersion)
		}
		
		// Verify mTLS is enabled
		if config.ClientAuth != tls.RequireAndVerifyClientCert {
			t.Errorf("Expected RequireAndVerifyClientCert, got: %d", config.ClientAuth)
		}
		
		// Verify CA pool is set
		if config.ClientCAs == nil {
			t.Error("ClientCAs is nil, expected CA pool")
		}
		
		// Verify server certificate is loaded
		if len(config.Certificates) != 1 {
			t.Errorf("Expected 1 certificate, got: %d", len(config.Certificates))
		}
	})
	
	t.Run("missing server certificate", func(t *testing.T) {
		_, err := ServerConfig("nonexistent.pem", serverKey, caCert)
		if err == nil {
			t.Error("Expected error for missing certificate, got nil")
		}
	})
	
	t.Run("missing server key", func(t *testing.T) {
		_, err := ServerConfig(serverCert, "nonexistent.pem", caCert)
		if err == nil {
			t.Error("Expected error for missing key, got nil")
		}
	})
	
	t.Run("missing CA certificate", func(t *testing.T) {
		_, err := ServerConfig(serverCert, serverKey, "nonexistent.pem")
		if err == nil {
			t.Error("Expected error for missing CA, got nil")
		}
	})
}

func TestHTTPServerConfig(t *testing.T) {
	t.Run("valid certificates", func(t *testing.T) {
		config, err := HTTPServerConfig(serverCert, serverKey)
		if err != nil {
			t.Fatalf("HTTPServerConfig failed: %v", err)
		}
		
		// Verify TLS 1.3
		if config.MinVersion != tls.VersionTLS13 {
			t.Errorf("Expected TLS 1.3, got: %d", config.MinVersion)
		}
		
		// Verify NO mTLS for HTTP (web UI doesn't need client certs)
		if config.ClientAuth != tls.NoClientCert {
			t.Errorf("Expected NoClientCert for HTTP, got: %d", config.ClientAuth)
		}
		
		// Verify server certificate is loaded
		if len(config.Certificates) != 1 {
			t.Errorf("Expected 1 certificate, got: %d", len(config.Certificates))
		}
	})
	
	t.Run("missing certificate", func(t *testing.T) {
		_, err := HTTPServerConfig("nonexistent.pem", serverKey)
		if err == nil {
			t.Error("Expected error for missing certificate, got nil")
		}
	})
}

func TestClientConfig(t *testing.T) {
	t.Run("valid certificates", func(t *testing.T) {
		config, err := ClientConfig(clientCert, clientKey, caCert)
		if err != nil {
			t.Fatalf("ClientConfig failed: %v", err)
		}
		
		// Verify TLS 1.3
		if config.MinVersion != tls.VersionTLS13 {
			t.Errorf("Expected TLS 1.3, got: %d", config.MinVersion)
		}
		
		// Verify client certificate is loaded
		if len(config.Certificates) != 1 {
			t.Errorf("Expected 1 certificate, got: %d", len(config.Certificates))
		}
		
		// Verify RootCAs is set
		if config.RootCAs == nil {
			t.Error("RootCAs is nil, expected CA pool")
		}
	})
	
	t.Run("missing client certificate", func(t *testing.T) {
		_, err := ClientConfig("nonexistent.pem", clientKey, caCert)
		if err == nil {
			t.Error("Expected error for missing certificate, got nil")
		}
	})
}

func TestTLSVersionEnforcement(t *testing.T) {
	configs := []struct {
		name   string
		config *tls.Config
	}{
		{"ServerConfig", mustGetConfig(t, func() (*tls.Config, error) {
			return ServerConfig(serverCert, serverKey, caCert)
		})},
		{"HTTPServerConfig", mustGetConfig(t, func() (*tls.Config, error) {
			return HTTPServerConfig(serverCert, serverKey)
		})},
		{"ClientConfig", mustGetConfig(t, func() (*tls.Config, error) {
			return ClientConfig(clientCert, clientKey, caCert)
		})},
	}
	
	for _, tc := range configs {
		t.Run(tc.name, func(t *testing.T) {
			// Verify TLS 1.3 is enforced
			if tc.config.MinVersion != tls.VersionTLS13 {
				t.Errorf("Expected TLS 1.3, got: 0x%04X", tc.config.MinVersion)
			}
		})
	}
}

func mustGetConfig(t *testing.T, fn func() (*tls.Config, error)) *tls.Config {
	t.Helper()
	config, err := fn()
	if err != nil {
		t.Fatalf("Failed to get config: %v", err)
	}
	return config
}

