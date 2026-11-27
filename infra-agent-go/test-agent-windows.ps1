# Windows Agent Test Script
# Save as: test-agent-windows.ps1

Write-Host "=== UnifiedOps Agent Test (Windows) ===" -ForegroundColor Cyan

# ВАЖНО: Замените на ваш реальный API key из Control Plane UI
$API_KEY = "ak_sDgbYS4NGAMPYWJKe4aZH9GXMx1NFto7IucdWnoqgu8="

if ($API_KEY -eq "REPLACE_WITH_YOUR_API_KEY") {
    Write-Host "ERROR: Please set your real API key in this script!" -ForegroundColor Red
    Write-Host "1. Open Control Plane UI: http://localhost:8444" -ForegroundColor Yellow
    Write-Host "2. Login as admin" -ForegroundColor Yellow
    Write-Host "3. Create API Key: Organizations -> API Keys -> Create" -ForegroundColor Yellow
    Write-Host "4. Copy the key and replace REPLACE_WITH_YOUR_API_KEY in this script" -ForegroundColor Yellow
    exit 1
}

# Установить переменные окружения
Write-Host "Setting environment variables..." -ForegroundColor Green

$env:AGENT_API_KEY = $API_KEY
$env:SERVER_URL = "localhost:9444"
$env:ENABLE_TLS = "true"

# Пути к сертификатам (абсолютные пути)
$env:TLS_CA_FILE = "D:\project\ai-devops\pki\ca\ca.pem"
$env:TLS_CERT_FILE = "D:\project\ai-devops\pki\clients\agent.pem"
$env:TLS_KEY_FILE = "D:\project\ai-devops\pki\clients\agent-key.pem"

# Проверить что сертификаты существуют
Write-Host "Checking certificates..." -ForegroundColor Green
$requiredFiles = @(
    $env:TLS_CA_FILE,
    $env:TLS_CERT_FILE,
    $env:TLS_KEY_FILE
)

foreach ($file in $requiredFiles) {
    if (-Not (Test-Path $file)) {
        Write-Host "ERROR: Certificate not found: $file" -ForegroundColor Red
        exit 1
    }
}

Write-Host "All certificates found!" -ForegroundColor Green

# Проверить что Control Plane доступен
Write-Host "Checking Control Plane connectivity..." -ForegroundColor Green
$tcpTest = Test-NetConnection localhost -Port 9444 -WarningAction SilentlyContinue
if (-Not $tcpTest.TcpTestSucceeded) {
    Write-Host "ERROR: Cannot connect to Control Plane on port 9444" -ForegroundColor Red
    Write-Host "Make sure Docker Compose is running: docker compose ps" -ForegroundColor Yellow
    exit 1
}

Write-Host "Control Plane is accessible!" -ForegroundColor Green

# Запустить агента
Write-Host "`n=== Starting Agent ===" -ForegroundColor Cyan
Write-Host "Press Ctrl+C to stop`n" -ForegroundColor Yellow

cd D:\project\ai-devops\infra-agent-go
.\infra-agent.exe
