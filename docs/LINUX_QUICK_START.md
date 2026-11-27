# Linux Agent — Quick Start

## WSL (на той же Windows машине)

```bash
# 1. В WSL терминале
cd ~
mkdir -p unifiedops/certs
cp -r /mnt/d/project/ai-devops/infra-agent-go unifiedops/
cp /mnt/d/project/ai-devops/pki/ca/ca.pem unifiedops/certs/
cp /mnt/d/project/ai-devops/pki/clients/agent.pem unifiedops/certs/
cp /mnt/d/project/ai-devops/pki/clients/agent-key.pem unifiedops/certs/

# 2. Установить переменные (замените API key на ваш!)
export AGENT_API_KEY="ak_sDgbYS4NGAMPYWJKe4aZH9GXMx1NFto7IucdWnoqgu8="
export ENABLE_MTLS="true"
export CERT_FILE="$HOME/unifiedops/certs/agent.pem"
export KEY_FILE="$HOME/unifiedops/certs/agent-key.pem"
export CA_FILE="$HOME/unifiedops/certs/ca.pem"

# 3. Скомпилировать и запустить
cd ~/unifiedops/infra-agent-go
go build -o infra-agent-linux cmd/agent/main.go
./infra-agent-linux
```

**Ожидаемый вывод:**
```
✅ Connected with mTLS (TLS 1.3 + client certificate)
✅ Agent registered: xxxx
   Status: pending
⚠️  Command processor is DISABLED
💓 Heartbeat started
```

## Удалённый Linux

**1. На Windows — создать архив:**
```powershell
cd D:\project\ai-devops
tar -czf agent-linux.tar.gz infra-agent-go/ pki/
scp agent-linux.tar.gz user@linux-server:/tmp/
```

**2. На Linux — распаковать и запустить:**
```bash
cd ~ && tar -xzf /tmp/agent-linux.tar.gz

export AGENT_API_KEY="your-key-here"
export ENABLE_MTLS="true"
export CERT_FILE="$HOME/pki/clients/agent.pem"
export KEY_FILE="$HOME/pki/clients/agent-key.pem"
export CA_FILE="$HOME/pki/ca/ca.pem"
export SERVER_URL="192.168.1.100:9444"  # IP вашего Control Plane

cd infra-agent-go
go build -o infra-agent-linux cmd/agent/main.go
./infra-agent-linux
```

## Проверка в БД

```powershell
# На Windows
docker exec -it aidevops-postgres-go psql -U aidevops -d aidevops -c "SELECT hostname, platform, status FROM agents ORDER BY created_at DESC;"
```

Должно показать:
- 1 Windows agent
- 1 Linux agent
- Оба в статусе `pending`

## Troubleshooting

**"Cannot connect"** → Проверить firewall на Windows
**"Certificate error"** → Проверить пути к cert файлам  
**"API key required"** → ✅ Правильно! Установить AGENT_API_KEY

---

Полная документация: `docs/LINUX_AGENT_TESTING.md`
