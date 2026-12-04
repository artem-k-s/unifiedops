# TLS/mTLS Testing Guide

## 🎯 Overview

This guide covers testing the TLS/mTLS implementation in AI-DevOps platform.

## 🧪 Test Types

### 1. Unit Tests (`internal/tlsconfig/tlsconfig_test.go`)

Tests individual TLS configuration functions:
- `TestServerConfig` - Server mTLS configuration
- `TestHTTPServerConfig` - HTTP server TLS configuration
- `TestClientConfig` - Client mTLS configuration
- `TestTLSVersionEnforcement` - TLS 1.3 enforcement
- Error handling for invalid certificates

**Coverage:** Certificate loading, TLS version, cipher suites

### 2. Integration Tests (`control-plane-go/tests/integration/tls_mtls_test.go`)

Tests actual gRPC connections with mTLS:
- `TestGRPCWithMTLS/trusted_client` - Valid client certificate accepted
- `TestGRPCWithMTLS/no_client_certificate` - Connection rejected without a client certificate
- `TestGRPCWithMTLS/untrusted_client_certificate` - Certificate from another CA rejected

The test calls `ReportInventory` through a real gRPC server using mTLS. This requires test certificates and runs without PostgreSQL.

## 🚀 Quick Start

### Step 1: Generate Test Certificates

```bash
make gen-test-certs
```

This creates test certificates in `control-plane-go/testdata/certs/`.

### Step 2: Run Tests

```bash
# Run all TLS/mTLS tests
make test-tls

# Run unit tests only
make test-unit

# Run the gRPC transport tests only
go -C control-plane-go test -v -run TestGRPCWithMTLS ./tests/integration

# Run all tests with coverage
make test-coverage
```

## 📋 Test Certificates

Test certificates are auto-generated and include:

```
testdata/certs/
├── ca/
│   ├── ca.pem           # Test CA certificate
│   └── ca-key.pem       # Test CA private key
├── server/
│   ├── server.pem       # Test server certificate
│   └── server-key.pem   # Test server private key
└── client/
    ├── client.pem       # Valid test client certificate
    ├── client-key.pem   # Valid test client private key
    ├── invalid.pem      # Invalid client certificate (for negative tests)
    └── invalid-key.pem  # Invalid client private key
```

**Note:** Test certificates are `.gitignore`d and NOT committed to repository.

## ✅ Expected Results

### Unit Tests

```bash
$ make test-unit
🧪 Running unit tests...
=== RUN   TestServerConfig
=== RUN   TestServerConfig/valid_certificates
=== RUN   TestServerConfig/missing_server_certificate
=== RUN   TestServerConfig/missing_server_key
=== RUN   TestServerConfig/missing_CA_certificate
--- PASS: TestServerConfig (0.01s)
=== RUN   TestHTTPServerConfig
--- PASS: TestHTTPServerConfig (0.00s)
=== RUN   TestClientConfig
--- PASS: TestClientConfig (0.00s)
=== RUN   TestTLSVersionEnforcement
--- PASS: TestTLSVersionEnforcement (0.00s)
PASS
ok  	github.com/ai-devops/control-plane/internal/tlsconfig	0.025s
✅ Unit tests passed
```

### Integration Tests

The verbose Go run reports `PASS` for `trusted_client`, `no_client_certificate`, and `untrusted_client_certificate`.

## 🐛 Troubleshooting

### Error: "Test certificates not found"

```bash
make gen-test-certs
```

## 🔒 Security Validation

These tests validate:

✅ **TLS 1.3 enforcement** - Older TLS versions rejected  
✅ **mTLS client authentication** - Agents must have valid certificates  
✅ **Certificate chain validation** - Certificates must be signed by our CA  
✅ **Invalid certificate rejection** - Self-signed or expired certificates rejected  
✅ **Cipher suite restrictions** - Only secure AEAD ciphers allowed  

## 📊 Coverage

Current test coverage for TLS/mTLS:
- `internal/tlsconfig`: **~85%** (all critical paths covered)
- Integration tests: **3 scenarios** (valid, no cert, invalid cert)

## 🎯 CI/CD Integration

Tests run automatically in CI/CD:

```yaml
# .github/workflows/test.yml
- name: Generate test certificates
  run: make gen-test-certs
  
- name: Start test database
  run: make test-db-up
  
- name: Run all tests
  run: make test-all
```

## 📚 References

- [TLS 1.3 RFC 8446](https://datatracker.ietf.org/doc/html/rfc8446)
- [Go crypto/tls Documentation](https://pkg.go.dev/crypto/tls)
- [gRPC Authentication Guide](https://grpc.io/docs/guides/auth/)
