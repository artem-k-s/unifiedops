#!/bin/sh
# Linux/WSL Agent Test Script
# Save as: test-agent-linux.sh

echo "=== UnifiedOps Agent Test (Linux/WSL) ==="

# ВАЖНО: Замените на ваш реальный API key из Control Plane UI
API_KEY="ak_vhO_la_gpFFzoYPoZWJiYRO2VjdBFAUjR9RQQCNa9dc="

if [ "$API_KEY" = "REPLACE_WITH_YOUR_API_KEY" ]; then
    echo "ERROR: Please set your real API key in this script!"
    echo "1. Open Control Plane UI: http://localhost:8444"
    echo "2. Login as admin"
    echo "3. Create API Key: Organizations -> API Keys -> Create"
    echo "4. Copy the key and replace REPLACE_WITH_YOUR_API_KEY in this script"
    exit 1
fi

# Установить переменные окружения
echo "Setting environment variables..."

export AGENT_API_KEY="$API_KEY"
export SERVER_URL="localhost:9444"
export ENABLE_TLS="true"

# Пути к сертификатам (для WSL используем /mnt/d/...)
# Если запускаете на отдельной Linux машине - скопируйте сертификаты туда
if [ -d "/mnt/d/project/ai-devops" ]; then
    # WSL
    export TLS_CA_FILE="/mnt/d/project/ai-devops/pki/ca/ca.pem"
    export TLS_CERT_FILE="/mnt/d/project/ai-devops/pki/clients/agent.pem"
    export TLS_KEY_FILE="/mnt/d/project/ai-devops/pki/clients/agent-key.pem"
    AGENT_DIR="/mnt/d/project/ai-devops/infra-agent-go"
else
    # Standalone Linux
    export TLS_CA_FILE="/path/to/pki/ca/ca.pem"
    export TLS_CERT_FILE="/path/to/pki/clients/agent.pem"
    export TLS_KEY_FILE="/path/to/pki/clients/agent-key.pem"
    AGENT_DIR="/path/to/infra-agent-go"
fi

# Проверить что сертификаты существуют
echo "Checking certificates..."
for file in "$TLS_CA_FILE" "$TLS_CERT_FILE" "$TLS_KEY_FILE"; do
    if [ ! -f "$file" ]; then
        echo "ERROR: Certificate not found: $file"
        exit 1
    fi
done
echo "All certificates found!"

# Перейти в директорию агента
cd "$AGENT_DIR" || exit 1

# Скомпилировать агента для Linux (если ещё не скомпилирован)
if [ ! -f "./infra-agent-linux" ]; then
    echo "Compiling agent for Linux..."
    go build -o infra-agent-linux cmd/agent/main.go
    chmod +x infra-agent-linux
    echo "Agent compiled!"
fi

# Проверить что Control Plane доступен
echo "Checking Control Plane connectivity..."
if ! nc -zv localhost 9444 2>&1 | grep -q succeeded; then
    echo "ERROR: Cannot connect to Control Plane on port 9444"
    echo "Make sure Docker Compose is running: docker compose ps"
    exit 1
fi
echo "Control Plane is accessible!"

# Запустить агента
echo ""
echo "=== Starting Agent ==="
echo "Press Ctrl+C to stop"
echo ""

./infra-agent-linux
