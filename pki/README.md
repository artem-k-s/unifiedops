# PKI - Certificate Infrastructure

This directory contains TLS/mTLS certificates for AI-DevOps platform.

## 🔐 Structure

```
pki/
├── ca/              # Certificate Authority
│   ├── ca.pem       # Root CA certificate (public)
│   └── ca-key.pem   # Root CA private key (SECRET!)
├── server/          # Control Plane certificates
│   ├── server.pem      # Server certificate
│   └── server-key.pem  # Server private key (SECRET!)
└── clients/         # Agent certificates
    ├── agent.pem       # Client certificate
    └── agent-key.pem   # Client private key (SECRET!)
```

## 🚀 Quick Start

### Linux/macOS:
```bash
cd pki
chmod +x generate-certs.sh
./generate-certs.sh
```

### Windows (PowerShell):
```powershell
# Install cfssl manually from: https://github.com/cloudflare/cfssl/releases
# Then run:
cd pki
.\generate-certs.ps1
```

### Docker:
```bash
docker run --rm -v $(pwd)/pki:/pki -w /pki cfssl/cfssl /bin/bash generate-certs.sh
```

## 📋 Certificate Details

- **CA Certificate**: Valid for 10 years (87600h)
- **Server Certificate**: RSA 2048, valid for 10 years
- **Client Certificate**: RSA 2048, valid for 10 years

## 🔒 Security

**NEVER commit private keys to git!**

`.gitignore` already excludes:
- `*.pem` (all certificate files)
- `*.key` (all key files)
- `*.csr` (certificate signing requests)

## 🔄 Certificate Rotation

To rotate certificates:

```bash
cd pki
./generate-certs.sh
# Restart control-plane and agents
docker-compose restart control-plane
```

## 🧪 Testing

Verify certificates:

```bash
# Check CA certificate
openssl x509 -in pki/ca/ca.pem -text -noout

# Check server certificate
openssl x509 -in pki/server/server.pem -text -noout

# Verify certificate chain
openssl verify -CAfile pki/ca/ca.pem pki/server/server.pem
```

## 📚 References

- [cfssl documentation](https://github.com/cloudflare/cfssl)
- [mTLS Best Practices](https://smallstep.com/hello-mtls/)
