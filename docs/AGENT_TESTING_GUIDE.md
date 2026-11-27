# Agent Testing Guide — Phase 0

## 🎯 Цель тестирования

Проверить что Phase 0 security fixes работают:
1. ✅ Agent не запускается без AGENT_API_KEY
2. ✅ Command execution заблокирован
3. ✅ Agent корректно работает с mTLS
4. ✅ Registration и heartbeat функционируют

---

## 📋 Prerequisite

**Control Plane должен быть запущен:**
```powershell
docker compose ps
# Проверить что control-plane в статусе "Up"
```

**Создать API Key через UI:**
1. Откройте: http://localhost:8444
2. Login (admin/admin или ваши credentials)
3. Перейдите: **Organizations** → **API Keys** → **Create New**
4. Name: `test-agent-windows` или `test-agent-linux`
5. Permissions: выберите `agent.*` (все agent permissions)
6. **Скопируйте созданный ключ!**

---

## 🪟 Windows Agent Testing

### Шаг 1: Подготовка скрипта

Отредактируйте `test-agent-windows.ps1`:
```powershell
$API_KEY = "ваш-реальный-api-key-здесь"
```

### Шаг 2: Запуск

```powershell
cd D:\project\ai-devops\infra-agent-go
.\test-agent-windows.ps1
```

### Ожидаемый вывод:

```
=== UnifiedOps Agent Test (Windows) ===
Setting environment variables...
Checking certificates...
All certificates found!
Checking Control Plane connectivity...
Control Plane is accessible!

=== Starting Agent ===
Press Ctrl+C to stop

🚀 AI-DevOps Infra Agent (Go) starting...
   Hostname: DESKTOP-XXXXX
   Platform: windows
   CPUs: 6
📊 OpenTelemetry: Enabled
⚠️  ========================================
⚠️  Command processor is DISABLED
⚠️  Arbitrary command execution blocked for security
⚠️  Typed operations will be available in Phase 1
⚠️  See: docs/SECURITY_BLOCKERS.md
⚠️  ========================================
🔌 Connecting to Control Plane at localhost:9444...
✅ Connected to Control Plane
📝 Registering agent...
✅ Agent registered: agent-id-xxxx (status: pending)
🔄 Heartbeat started (interval: 30s)
📊 Discovery started
```

---

## 🐧 Linux/WSL Agent Testing

### Шаг 1: Подготовка скрипта

Отредактируйте `test-agent-linux.sh`:
```bash
API_KEY="ваш-реальный-api-key-здесь"
```

### Шаг 2: Запуск в WSL

```powershell
# Открыть WSL
wsl

# В WSL терминале:
cd /mnt/d/project/ai-devops/infra-agent-go
chmod +x test-agent-linux.sh
./test-agent-linux.sh
```

### Ожидаемый вывод:

```
=== UnifiedOps Agent Test (Linux/WSL) ===
Setting environment variables...
Checking certificates...
All certificates found!
Compiling agent for Linux...
Agent compiled!
Checking Control Plane connectivity...
Control Plane is accessible!

=== Starting Agent ===
Press Ctrl+C to stop

🚀 AI-DevOps Infra Agent (Go) starting...
   Hostname: DESKTOP-XXXXX
   Platform: linux
   CPUs: 6
⚠️  ========================================
⚠️  Command processor is DISABLED
⚠️  ========================================
✅ Connected to Control Plane
✅ Agent registered: agent-id-yyyy (status: pending)
🔄 Heartbeat started
```

---

## ✅ Verification Checklist

После запуска обоих агентов проверьте:

### 1. Агенты зарегистрированы

**В UI:**
- http://localhost:8444/agents
- Должны видеть 2 агента (Windows + Linux)

**В БД:**
```powershell
docker exec -it aidevops-postgres-go psql -U aidevops -d aidevops -c "SELECT id, hostname, platform, status, last_heartbeat FROM agents ORDER BY created_at DESC;"
```

### 2. Heartbeat работает

Подождите 1-2 минуты, затем проверьте `last_heartbeat`:
```sql
SELECT hostname, last_heartbeat, 
       NOW() - last_heartbeat AS seconds_since_heartbeat 
FROM agents;
```

Должно быть `< 60 seconds`

### 3. Command processor заблокирован

В логах агента должно быть:
```
⚠️  Command processor is DISABLED
⚠️  Arbitrary command execution blocked for security
```

### 4. Discovery работает

```sql
SELECT agent_id, COUNT(*) as activities 
FROM agent_activities 
WHERE action = 'discovery' 
GROUP BY agent_id;
```

---

## 🧪 Negative Tests

### Test 1: Agent без API key

```powershell
# Windows
Remove-Item Env:\AGENT_API_KEY -ErrorAction SilentlyContinue
.\infra-agent.exe

# Ожидаем:
❌ AGENT_API_KEY environment variable is required. No default key allowed.
# Process exits
```

### Test 2: Command execution (через API)

Если у вас есть способ отправить команду через API/UI, попробуйте:
```
Command: "echo test"
```

**Ожидаемый результат:**
- Command создаётся в БД со status `pending`
- Agent получает команду
- Executor возвращает: `exit_code = -1`, `error = "SECURITY: Arbitrary command execution is disabled"`

---

## 🐛 Troubleshooting

### "Connection refused" или "EOF"

**Причина:** Агент пытается подключиться без TLS, а сервер требует mTLS

**Решение:** Убедитесь что:
```powershell
$env:ENABLE_TLS = "true"
$env:TLS_CA_FILE = "путь-к-ca.pem"
$env:TLS_CERT_FILE = "путь-к-agent.pem"
$env:TLS_KEY_FILE = "путь-к-agent-key.pem"
```

### "Certificate verify failed"

**Причина:** Неверные пути к сертификатам

**Решение:** Проверьте что файлы существуют:
```powershell
Test-Path D:\project\ai-devops\pki\ca\ca.pem
Test-Path D:\project\ai-devops\pki\clients\agent.pem
Test-Path D:\project\ai-devops\pki\clients\agent-key.pem
```

### "AGENT_API_KEY required"

**Это правильно!** Phase 0 fix работает. Установите API key.

---

## 📊 Expected Results Summary

| Test | Expected | Phase 0 Fix |
|------|----------|-------------|
| Start без AGENT_API_KEY | ❌ Fatal error | ✅ Работает |
| Start с AGENT_API_KEY | ✅ Success + warning | ✅ Работает |
| Command execution | ❌ Security error | ✅ Работает |
| Registration | ✅ Success | ✅ Работает |
| Heartbeat | ✅ Every 30s | ✅ Работает |
| Discovery | ✅ System info collected | ✅ Работает |

---

## 🚀 После успешного тестирования

Если все тесты прошли:
- ✅ Phase 0 пункты 1-3 подтверждены
- 🔄 Переход к пункту 4: Agent tenant binding
- 🔄 Затем пункты 5-9: остальные security fixes

**Пришлите вывод логов обоих агентов для подтверждения!**
