#!/bin/bash
# Generate test certificates for unit and integration tests
# These are ONLY for testing - DO NOT use in production!

set -e

echo "🧪 Generating test certificates..."

# Check if openssl is available
if ! command -v openssl &> /dev/null; then
    echo "❌ openssl not found. Please install openssl."
    exit 1
fi

# We're already in testdata directory
mkdir -p certs/ca certs/server certs/client
cd certs

# Git Bash should pass OpenSSL subjects through without rewriting them as paths.
export MSYS2_ARG_CONV_EXCL='/C='

# 1. Generate CA
echo "1️⃣  Generating test CA..."
openssl req -x509 -newkey rsa:2048 -nodes \
    -keyout ca/ca-key.pem \
    -out ca/ca.pem \
    -days 365 \
    -subj "/C=US/ST=Test/L=Test/O=UnifiedOps-Test/CN=Test CA"

# 2. Generate Server Certificate
echo "2️⃣  Generating test server certificate..."
openssl req -newkey rsa:2048 -nodes \
    -keyout server/server-key.pem \
    -out server/server.csr \
    -subj "/C=US/ST=Test/L=Test/O=UnifiedOps-Test/CN=localhost"

# Sign server certificate with SAN
echo "subjectAltName=DNS:localhost,DNS:control-plane,IP:127.0.0.1" > server/server-ext.cnf
openssl x509 -req -in server/server.csr \
    -CA ca/ca.pem -CAkey ca/ca-key.pem \
    -CAcreateserial \
    -out server/server.pem \
    -days 365 \
    -extfile server/server-ext.cnf

rm server/server.csr server/server-ext.cnf

# 3. Generate Client Certificate
echo "3️⃣  Generating test client certificate..."
openssl req -newkey rsa:2048 -nodes \
    -keyout client/client-key.pem \
    -out client/client.csr \
    -subj "/C=US/ST=Test/L=Test/O=UnifiedOps-Test/CN=test-agent"

# Sign client certificate
openssl x509 -req -in client/client.csr \
    -CA ca/ca.pem -CAkey ca/ca-key.pem \
    -CAcreateserial \
    -out client/client.pem \
    -days 365

# Reissue the same public key with a different serial and validity period.
openssl x509 -req -in client/client.csr \
    -CA ca/ca.pem -CAkey ca/ca-key.pem \
    -CAserial ca/ca.srl \
    -out client/renewed.pem \
    -days 366

# Separate SPKI for the rotation test.
openssl req -newkey rsa:2048 -nodes \
    -keyout client/rotated-key.pem -out client/rotated.csr \
    -subj "/O=UnifiedOps-Test/CN=test-agent"
openssl x509 -req -in client/rotated.csr -CA ca/ca.pem -CAkey ca/ca-key.pem \
    -CAserial ca/ca.srl -out client/rotated.pem -days 365

rm client/client.csr client/rotated.csr ca/ca.srl

# 4. Generate Invalid Certificate (self-signed, not from our CA)
echo "4️⃣  Generating invalid certificate (for negative tests)..."
openssl req -x509 -newkey rsa:2048 -nodes \
    -keyout client/invalid-key.pem \
    -out client/invalid.pem \
    -days 365 \
    -subj "/C=US/ST=Test/L=Test/O=Untrusted-Test-CA/CN=untrusted-agent"

echo ""
echo "✅ Test certificates generated!"
echo ""
echo "📁 Files:"
echo "   CA:      certs/ca/ca.pem"
echo "   Server:  certs/server/server.pem + server-key.pem"
echo "   Client:  certs/client/client.pem + client-key.pem"
echo "   Invalid: certs/client/invalid.pem + invalid-key.pem"
echo ""
echo "⚠️  These are TEST certificates only - do not use in production!"

