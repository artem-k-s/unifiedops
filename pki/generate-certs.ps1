# AI-DevOps PKI Setup (PowerShell)
Write-Host "🔐 AI-DevOps PKI Setup" -ForegroundColor Cyan
Write-Host "=======================" -ForegroundColor Cyan
Write-Host ""

# Check if cfssl is installed
if (!(Get-Command cfssl -ErrorAction SilentlyContinue)) {
    Write-Host "❌ cfssl not found!" -ForegroundColor Red
    Write-Host ""
    Write-Host "Please install cfssl manually:" -ForegroundColor Yellow
    Write-Host "1. Download from: https://github.com/cloudflare/cfssl/releases" -ForegroundColor Yellow
    Write-Host "2. Extract cfssl.exe and cfssljson.exe" -ForegroundColor Yellow
    Write-Host "3. Add to PATH or place in this directory" -ForegroundColor Yellow
    Write-Host ""
    Write-Host "Or use Docker:" -ForegroundColor Yellow
    Write-Host "  docker run --rm -v `${PWD}/pki:/pki -w /pki cfssl/cfssl /bin/bash generate-certs.sh" -ForegroundColor Yellow
    exit 1
}

# Create directories
New-Item -ItemType Directory -Path "ca" -Force | Out-Null
New-Item -ItemType Directory -Path "server" -Force | Out-Null
New-Item -ItemType Directory -Path "clients" -Force | Out-Null

Write-Host "1️⃣  Generating CA certificate..." -ForegroundColor Green
Set-Location ca
cfssl gencert -initca ..\ca-csr.json | cfssljson -bare ca
Write-Host "✅ CA certificate generated: pki/ca/ca.pem" -ForegroundColor Green

Write-Host ""
Write-Host "2️⃣  Generating server certificate..." -ForegroundColor Green
Set-Location ..\server
cfssl gencert `
  -ca=..\ca\ca.pem `
  -ca-key=..\ca\ca-key.pem `
  -config=..\ca-config.json `
  -profile=server `
  ..\server-csr.json | cfssljson -bare server
Write-Host "✅ Server certificate generated: pki/server/server.pem" -ForegroundColor Green

Write-Host ""
Write-Host "3️⃣  Generating client certificate (for agents)..." -ForegroundColor Green
Set-Location ..\clients
cfssl gencert `
  -ca=..\ca\ca.pem `
  -ca-key=..\ca\ca-key.pem `
  -config=..\ca-config.json `
  -profile=client `
  ..\client-csr.json | cfssljson -bare agent
Write-Host "✅ Client certificate generated: pki/clients/agent.pem" -ForegroundColor Green

Set-Location ..

Write-Host ""
Write-Host "✅ PKI Setup Complete!" -ForegroundColor Green
Write-Host ""
Write-Host "📁 Generated files:" -ForegroundColor Cyan
Write-Host "   CA:     pki/ca/ca.pem (Root CA)" -ForegroundColor White
Write-Host "   Server: pki/server/server.pem + server-key.pem" -ForegroundColor White
Write-Host "   Client: pki/clients/agent.pem + agent-key.pem" -ForegroundColor White
Write-Host ""
Write-Host "🔒 Keep private keys secure!" -ForegroundColor Yellow
Write-Host "   - pki/ca/ca-key.pem" -ForegroundColor Yellow
Write-Host "   - pki/server/server-key.pem" -ForegroundColor Yellow
Write-Host "   - pki/clients/agent-key.pem" -ForegroundColor Yellow
