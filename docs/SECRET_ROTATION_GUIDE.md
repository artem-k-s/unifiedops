# Secret Rotation Guide — UnifiedOps

**Версия:** Phase 0  
**Дата:** 2026-11-27

## Когда нужна ротация секретов

### НЕМЕДЛЕННАЯ ротация требуется если:

- ✅ Секрет был закоммичен в Git (даже если коммит удалён)
- ✅ Секрет попал в logs, traces, screenshots, tickets или документацию
- ✅ Секрет был отправлен по незащищённому каналу (email, chat, HTTP)
- ✅ Система с доступом к секрету была скомпрометирована
- ✅ Сотрудник с доступом к секрету покинул команду
- ✅ Секрет использовался в dev/test и случайно попал в production
- ✅ Истёк срок действия сертификата или политика требует ротации

### Плановая ротация рекомендуется:

- 🔄 PKI Certificates: каждые 90 дней (best practice) или перед истечением срока
- 🔄 API Keys: каждые 90 дней
- 🔄 Database Passwords: каждые 180 дней
- 🔄 JWT Secrets: каждые 365 дней (требует re-login всех пользователей)

---

## 1. TLS/mTLS Certificate Rotation

### 1.1 Проверка текущих сертификатов

```bash
# Проверить срок действия CA
openssl x509 -in pki/ca/ca.pem -noout -dates

# Проверить срок действия Server cert
openssl x509 -in pki/server/server.pem -noout -dates

# Проверить срок действия Agent cert
openssl x509 -in pki/clients/agent.pem -noout -dates
```

### 1.2 Генерация новых сертификатов

**Linux/macOS:**
```bash
cd pki

# Бэкап старых сертификатов
mkdir -p ../backup/pki-$(date +%Y%m%d)
cp -r ca/ server/ clients/ ../backup/pki-$(date +%Y%m%d)/

# Генерация новых
./generate-certs.sh

# Проверка новых сертификатов
openssl verify -CAfile ca/ca.pem server/server.pem
openssl verify -CAfile ca/ca.pem clients/agent.pem
```

**Windows (PowerShell):**
```powershell
cd pki

# Бэкап
$backupDir = "..\backup\pki-$(Get-Date -Format 'yyyyMMdd')"
New-Item -ItemType Directory -Force -Path $backupDir
Copy-Item -Recurse ca, server, clients $backupDir

# Генерация (требуется cfssl)
.\generate-certs.ps1

# Проверка
openssl verify -CAfile ca/ca.pem server/server.pem
```

### 1.3 Развёртывание новых сертификатов

**Control Plane (Docker Compose):**
```bash
# Сертификаты монтируются из ../pki в /certs
# После генерации новых просто перезапустить
cd go-deployment
docker-compose restart control-plane

# Проверить логи
docker-compose logs -f control-plane
# Ожидаем: "🔒 HTTPS enabled (TLS 1.3)"
# Ожидаем: "🔒 gRPC mTLS enabled..."
```

**Agents (ручная установка):**
```bash
# 1. Скопировать новые сертификаты на агент
scp pki/clients/agent.pem agent-host:/etc/unifiedops/certs/
scp pki/clients/agent-key.pem agent-host:/etc/unifiedops/certs/
scp pki/ca/ca.pem agent-host:/etc/unifiedops/certs/

# 2. Перезапустить агент
ssh agent-host
sudo systemctl restart unifiedops-agent

# 3. Проверить логи
sudo journalctl -u unifiedops-agent -f
# Ожидаем успешное подключение к gRPC server
```

### 1.4 Верификация

```bash
# Проверить что Control Plane принимает новый клиентский сертификат
openssl s_client -connect localhost:9444 \
  -cert pki/clients/agent.pem \
  -key pki/clients/agent-key.pem \
  -CAfile pki/ca/ca.pem

# Ожидаем: "Verify return code: 0 (ok)"
```

---

## 2. Database Password Rotation

### 2.1 Без простоя (rolling credential rotation)

```bash
# Подключиться к PostgreSQL
docker exec -it aidevops-postgres-go psql -U postgres -d aidevops

# 1. Создать нового пользователя с теми же правами
CREATE USER aidevops_new WITH PASSWORD 'NEW_STRONG_PASSWORD_HERE';
GRANT ALL PRIVILEGES ON DATABASE aidevops TO aidevops_new;
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO aidevops_new;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO aidevops_new;

# 2. Обновить .env файл Control Plane
DATABASE_URL=postgresql://aidevops_new:NEW_STRONG_PASSWORD_HERE@postgres:5432/aidevops

# 3. Перезапустить Control Plane
cd go-deployment
docker-compose restart control-plane

# 4. Проверить логи (должно быть "✅ Database connected")
docker-compose logs -f control-plane

# 5. Удалить старого пользователя
docker exec -it aidevops-postgres-go psql -U postgres -d aidevops
DROP USER aidevops;
```

### 2.2 Генерация strong password

```bash
# Генерация 24-символьного пароля
openssl rand -base64 24

# Или с alphanumeric + symbols
openssl rand -base64 32 | tr -d "=+/" | cut -c1-24
```

---

## 3. JWT Secret Rotation

**⚠️ ВНИМАНИЕ:** Смена JWT secret инвалидирует все существующие сессии!

```bash
# 1. Генерация нового секрета
NEW_JWT_SECRET=$(openssl rand -base64 32)
echo $NEW_JWT_SECRET

# 2. Уведомить пользователей о предстоящем logout

# 3. Обновить .env
JWT_SECRET=$NEW_JWT_SECRET

# 4. Перезапустить Control Plane
docker-compose restart control-plane

# 5. Инвалидировать все сессии в БД (опционально)
docker exec -it aidevops-postgres-go psql -U aidevops -d aidevops
DELETE FROM sessions;
```

---

## 4. Agent API Key Rotation

```bash
# 1. Генерация нового API key
NEW_API_KEY=$(openssl rand -hex 32)

# 2. Создать новый API key через Control Plane UI или API

# 3. Обновить конфигурацию агента
ssh agent-host
sudo nano /etc/unifiedops/agent.env
# AGENT_API_KEY=<new_key>

# 4. Перезапустить агент
sudo systemctl restart unifiedops-agent

# 5. Revoke старый API key через UI
```

---

## 5. Checklist ротации

```
[ ] Определён scope ротации
[ ] Запланирован maintenance window (если требуется)
[ ] Уведомлены затронутые пользователи/системы
[ ] Создан бэкап текущих credentials
[ ] Сгенерированы новые strong credentials
[ ] Обновлены конфигурационные файлы
[ ] Выполнен deployment/restart
[ ] Проверены логи на errors
[ ] Верифицирована работоспособность
[ ] Revoked/удалены старые credentials
[ ] Обновлена документация
[ ] Создан audit trail
[ ] Запланирована следующая ротация
```
