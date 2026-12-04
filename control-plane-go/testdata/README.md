# Test Data - TLS/mTLS Certificates

This directory contains test certificates for unit and integration tests.

## ⚠️ WARNING

**These certificates are FOR TESTING ONLY!**

- Do NOT use in production
- Do NOT commit generated `.pem` files to git
- The Windows test runner generates certificates when they are missing.

## 🔧 Generate Test Certificates

```bash
cd control-plane-go/testdata
bash generate-test-certs.sh
```

This creates:
- `ca/ca.pem` + `ca-key.pem` - Test CA
- `server/server.pem` + `server-key.pem` - Test server certificate
- `client/client.pem` + `client-key.pem` - Valid test client certificate
- `client/invalid.pem` + `invalid-key.pem` - Invalid client certificate (for negative tests)

## 📋 Test Coverage

These certificates are used by:
- `internal/tlsconfig/tlsconfig_test.go` - Unit tests
- `tests/integration/tls_mtls_test.go` - Integration tests

## 🧪 Running Tests

```bash
# Generate test certificates first
cd control-plane-go/testdata
bash generate-test-certs.sh

# Run unit tests
cd ..
go test ./internal/tlsconfig/...

# Run the integration tests for mTLS
go test -v -run TestGRPCWithMTLS ./tests/integration
```
