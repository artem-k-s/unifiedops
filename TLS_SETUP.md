# TLS/mTLS Setup Guide

## 🎯 Overview

AI-DevOps Platform supports TLS 1.3 for secure communications:
- **HTTPS** for Web UI (TLS, no client certificates required)
- **gRPC with mTLS** for Agent authentication (mutual TLS with client certificates)

## 🔐 Quick Start

### Step 1: Generate Certificates

Using Docker (recommended):
```bash
cd pki
docker run --rm -v $(pwd):/pki -w /pki cfssl/cfssl /bin/bash -c "
  apt-get update && apt-get install -y curl && \
  curl -L https://github.com/cloudflare/cfssl/releases/download/v1.6.4/cfssl_1.6.4_linux_amd64 -o /usr/local/bin/cfssl && \
  curl -L https://github.com/cloudflare/cfssl/releases/download/v1.6.4/cfssljson_1.6.4_linux_amd64 -o /usr/local/bin/cfssljson && \
  chmod +x /usr/local/bin/cfssl /usr/local/bin/cfssljson && \
  ./generate-certs.sh
"
```

Or on Linux/macOS:
```bash
cd pki
chmod +x generate-certs.sh
./generate-certs.sh
```

Or on Windows PowerShell:
```powershell
cd pki
.\generate-certs.ps1
```

This creates:
```
pki/
├── ca/
│   ├── ca.pem           # Root CA certificate
│   └── ca-key.pem       # Root CA private key (SECRET!)
├── server/
│   ├── server.pem       # Server certificate
│   └── server-key.pem   # Server private key (SECRET!)
└── clients/
    ├── agent.pem        # Client certificate
    └── agent-key.pem    # Client private key (SECRET!)
```

### Step 2: Enable TLS in Control Plane

Edit `go-deployment/docker-compose.yml`:

```yaml
control-plane:
  environment:
    ENABLE_TLS: "true"     # Enable HTTPS
    ENABLE_MTLS: "true"    # Enable mTLS for agents
  volumes:
    - ../pki:/certs:ro     # Mount certificates (READ-ONLY!)
```

### Step 3: Restart Control Plane

```bash
cd go-deployment
docker-compose stop control-plane
docker-compose up -d control-plane
docker-compose logs -f control-plane
```

You should see:
```
🔒 HTTPS enabled (TLS 1.3)
🔒 gRPC mTLS enabled (TLS 1.3 + client certificate verification)
```

### Step 4: Configure Agents

For Docker agents, add to docker-compose.yml:

```yaml
agent:
  environment:
    ENABLE_MTLS: "true"
    CERT_FILE: /certs/clients/agent.pem
    KEY_FILE: /certs/clients/agent-key.pem
    CA_FILE: /certs/ca/ca.pem
  volumes:
    - ../pki:/certs:ro
```

For standalone agents:
```bash
./infra-agent-linux \
  --grpc control-plane.example.com:9444 \
  --enable-mtls \
  --cert /path/to/agent.pem \
  --key /path/to/agent-key.pem \
  --ca /path/to/ca.pem
```

## 🔍 Verification

### Check TLS Version

```bash
# Test HTTPS (Web UI)
openssl s_client -connect localhost:8444 -tls1_3

# Test gRPC mTLS
openssl s_client -connect localhost:9444 -tls1_3 \
  -cert pki/clients/agent.pem \
  -key pki/clients/agent-key.pem \
  -CAfile pki/ca/ca.pem
```

### Verify Certificates

```bash
# Check server certificate
openssl x509 -in pki/server/server.pem -text -noout | grep "Subject:\|Issuer:\|Not"

# Check client certificate
openssl x509 -in pki/clients/agent.pem -text -noout | grep "Subject:\|Issuer:\|Not"

# Verify certificate chain
openssl verify -CAfile pki/ca/ca.pem pki/server/server.pem
openssl verify -CAfile pki/ca/ca.pem pki/clients/agent.pem
```

### Check Control Plane Logs

```bash
docker-compose logs control-plane | grep -E "TLS|mTLS|certificate"
```

Expected output:
```
✅ Loaded server certificate: /certs/server/server.pem
✅ Loaded CA certificate: /certs/ca/ca.pem
🔒 HTTPS enabled (TLS 1.3)
🔒 gRPC mTLS enabled (TLS 1.3 + client certificate verification)
```

## 🚨 Security Considerations

### Certificate Storage

**NEVER commit private keys to git!**

`.gitignore` already excludes:
- `*.pem` (all certificate files)
- `*.key` (all key files)
- `*.csr` (certificate signing requests)

### File Permissions

Set proper permissions:
```bash
# CA private key (most sensitive)
chmod 400 pki/ca/ca-key.pem

# Server private key
chmod 400 pki/server/server-key.pem

# Client private keys
chmod 400 pki/clients/*.pem
```

### Production Deployment

For production:

1. **Use proper CA**: Replace self-signed CA with organizational CA
2. **Certificate expiry**: Set shorter expiry (1 year instead of 10)
3. **Certificate rotation**: Implement automated rotation
4. **Hardware Security Module (HSM)**: Store CA private key in HSM
5. **Certificate Revocation List (CRL)**: Implement CRL checking

## 🔄 Certificate Rotation

### When to Rotate

- Every 1 year (production recommendation)
- When certificate is compromised
- When employee with access leaves
- As part of security audit

### How to Rotate

```bash
# 1. Generate new certificates
cd pki
./generate-certs.sh

# 2. Update Control Plane
docker-compose restart control-plane

# 3. Update all agents (rolling update)
# Update agent certificates one by one
# Agents will reconnect automatically
```

## 🧪 Testing Without TLS

For development/testing, you can disable TLS:

```yaml
control-plane:
  environment:
    ENABLE_TLS: "false"
    ENABLE_MTLS: "false"
```

⚠️ **WARNING**: Never disable TLS in production!

## 🐛 Troubleshooting

### Error: "certificate signed by unknown authority"

**Cause**: Agent doesn't trust the CA certificate.

**Fix**: Ensure `CA_FILE` points to the correct CA certificate.

### Error: "tls: bad certificate"

**Cause**: Client certificate is invalid or not signed by the CA.

**Fix**: Regenerate client certificate using the same CA.

### Error: "x509: certificate has expired"

**Cause**: Certificate expired.

**Fix**: Generate new certificates.

### Error: "failed to load certificate"

**Cause**: Certificate file not found or wrong path.

**Fix**: Check file paths and docker volume mounts.

## 📚 References

- [TLS 1.3 Specification](https://datatracker.ietf.org/doc/html/rfc8446)
- [mTLS Best Practices](https://smallstep.com/hello-mtls/)
- [cfssl Documentation](https://github.com/cloudflare/cfssl)
- [gRPC Security](https://grpc.io/docs/guides/auth/)
