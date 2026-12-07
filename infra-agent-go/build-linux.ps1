# Build Linux agent binary

Write-Host "🔨 Building UnifiedOps Agent for Linux..." -ForegroundColor Green

$env:GOOS = "linux"
$env:GOARCH = "amd64"

go build -o bin/infra-agent-linux cmd/agent/main.go

if ($LASTEXITCODE -eq 0) {
    Write-Host "✅ Linux binary built successfully: bin/infra-agent-linux" -ForegroundColor Green
    Write-Host ""
    Write-Host "📦 File info:" -ForegroundColor Cyan
    Get-Item bin/infra-agent-linux | Select-Object Name, Length, LastWriteTime
    Write-Host ""
    Write-Host "📋 Next steps:" -ForegroundColor Yellow
    Write-Host "  1. Copy to Linux: scp bin/infra-agent-linux user@host:/opt/infra-agent/"
    Write-Host "  2. Make executable: chmod +x /opt/infra-agent/infra-agent-linux"
    Write-Host "  3. Install service: sudo cp deploy/systemd/infra-agent.service /etc/systemd/system/"
    Write-Host "  4. Start service: sudo systemctl start infra-agent"
} else {
    Write-Host "❌ Build failed" -ForegroundColor Red
}