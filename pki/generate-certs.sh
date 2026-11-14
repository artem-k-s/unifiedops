#!/bin/bash
set -e

echo "🔐 AI-DevOps PKI Setup"
echo "======================="

# Check if cfssl is installed
if ! command -v cfssl &> /dev/null; then
    echo "❌ cfssl not found. Installing..."
    
    # Detect OS
    if [[ "$OSTYPE" == "linux-gnu"* ]]; then
        # Linux
        curl -L https://github.com/cloudflare/cfssl/releases/download/v1.6.4/cfssl_1.6.4_linux_amd64 -o /usr/local/bin/cfssl
        curl -L https://github.com/cloudflare/cfssl/releases/download/v1.6.4/cfssljson_1.6.4_linux_amd64 -o /usr/local/bin/cfssljson
        chmod +x /usr/local/bin/cfssl /usr/local/bin/cfssljson
    elif [[ "$OSTYPE" == "darwin"* ]]; then
        # macOS
        brew install cfssl
    else
        echo "❌ Unsupported OS. Please install cfssl manually."
        exit 1
    fi
    
    echo "✅ cfssl installed"
fi

# Create directories
mkdir -p pki/ca pki/server pki/clients

echo ""
echo "1️⃣  Generating CA certificate..."
cd pki/ca
cfssl gencert -initca ../ca-csr.json | cfssljson -bare ca
echo "✅ CA certificate generated: pki/ca/ca.pem"

echo ""
echo "2️⃣  Generating server certificate..."
cd ../server
cfssl gencert \
  -ca=../ca/ca.pem \
  -ca-key=../ca/ca-key.pem \
  -config=../ca-config.json \
  -profile=server \
  ../server-csr.json | cfssljson -bare server
echo "✅ Server certificate generated: pki/server/server.pem"

echo ""
echo "3️⃣  Generating client certificate (for agents)..."
cd ../clients
cfssl gencert \
  -ca=../ca/ca.pem \
  -ca-key=../ca/ca-key.pem \
  -config=../ca-config.json \
  -profile=client \
  ../client-csr.json | cfssljson -bare agent
echo "✅ Client certificate generated: pki/clients/agent.pem"

cd ../..

echo ""
echo "✅ PKI Setup Complete!"
echo ""
echo "📁 Generated files:"
echo "   CA:     pki/ca/ca.pem (Root CA)"
echo "   Server: pki/server/server.pem + server-key.pem"
echo "   Client: pki/clients/agent.pem + agent-key.pem"
echo ""
echo "🔒 Keep private keys secure!"
echo "   - pki/ca/ca-key.pem"
echo "   - pki/server/server-key.pem"
echo "   - pki/clients/agent-key.pem"
