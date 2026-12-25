# Модель безопасности

- status: mixed (AS-IS ниже; TO-BE — в разделе «Модель безопасности TO-BE»)
- applies_to: strategy-2027
- last_verified: 2026-12-25

## Модель безопасности TO-BE (strategy-2027)

- **Двойная изоляция компаний:** проверка scope в UnifiedOps **и** нативный scope продукта (host group / mesh
  group / Wazuh group / GLPI entity). Если модель доступа продукта не гарантирует изоляцию — отдельный экземпляр
  на организацию (см. ADR-0015).
- **Изоляция общей инфраструктуры:** PostgreSQL — отдельные базы, владелец и прикладная роль, явный `REVOKE
  CONNECT` на чужие базы; `search_path` не является границей. Valkey/Redis — логические DB и префиксы **не**
  считаются границей безопасности, требуется отдельный экземпляр или ACL-пользователь с сетевой политикой.
- **Идентичность:** OIDC обязателен, Keycloak — рекомендованный и заменяемый IdP, MFA обязательна до эксплуатации,
  step-up для опасных операций (ADR-0011).
- **Аудит:** append-only, события входов/прав/устройств/операций/сессий/интеграций; подтверждённые дефекты
  текущей реализации остаются открытыми ([SECURITY_BLOCKERS.md](../SECURITY_BLOCKERS.md)).
- **Секреты:** файлы/OpenBao, `secret_ref`, ротация, запрет вывода в логи и аудит.
- **ИИ:** данные недоверенны, детерминированные фильтры запрета секретов, DLP-гейт, лимиты, аудит вызовов,
  действия только с approval (ADR-0012).
- **Независимый аварийный контур** вне платформы (ADR-0014).

## Основные принципы

1. **Zero Trust** - не доверяем никому по умолчанию
2. **Defense in Depth** - многоуровневая защита
3. **Least Privilege** - минимальные необходимые привилегии
4. **Audit Everything** - полный аудит всех действий
5. **Secure by Default** - безопасная конфигурация из коробки

---

## 1. Authentication & Authorization

### 1.1 Agent Authentication

**mTLS (Mutual TLS)**

Все коммуникации между агентами и Control Plane защищены mTLS:

```
┌─────────────────────────────────────────────┐
│  Certificate Authority (Control Plane)      │
│                                             │
│  Root CA                                    │
│    └── Intermediate CA                      │
│         ├── Server Certificate              │
│         │   (Control Plane)                 │
│         └── Client Certificates             │
│             (Agents)                        │
└─────────────────────────────────────────────┘
```

**Процесс выпуска сертификата**:

1. Agent генерирует приватный ключ (локально, никогда не передается)
2. Agent создает CSR (Certificate Signing Request)
3. CSR отправляется в Control Plane при регистрации
4. Admin утверждает агента
5. Control Plane подписывает сертификат своим CA
6. Сертификат отправляется агенту
7. Последующие соединения используют mTLS

**Параметры сертификата**:
```
Subject: CN=<agent-id>, O=<tenant-id>
Validity: 365 days
Key Usage: Digital Signature, Key Encipherment
Extended Key Usage: Client Authentication
```

### 1.2 User Authentication

**Методы**:
- Local credentials (username/password с bcrypt)
- LDAP/Active Directory (future)
- OAuth2/OIDC (future)
- API Keys для сервисных аккаунтов

**Session Management**:
- JWT tokens
- Refresh tokens
- Session хранится в Redis
- Automatic expiration (default: 24h)

### 1.3 Authorization (RBAC)

**Роли**:

```yaml
roles:
  - name: admin
    permissions:
      - agents:*
      - jobs:*
      - policies:*
      - users:*
      
  - name: operator
    permissions:
      - agents:read
      - agents:approve
      - jobs:create
      - jobs:read
      - jobs:cancel
      
  - name: viewer
    permissions:
      - agents:read
      - jobs:read
      - inventory:read
```

**Tenant Isolation**:
- Каждый пользователь принадлежит одному tenant
- Все API запросы фильтруются по tenant_id
- Row-level security в PostgreSQL
- Агенты видны только в своем tenant

---

## 2. Network Security

### 2.1 Communication Channels

**Agent → Control Plane**:
- gRPC over mTLS
- Port: 9443 (configurable)
- Protocol: HTTP/2

**User/UI → Control Plane**:
- HTTPS (TLS 1.3)
- Port: 8443 (configurable)
- REST API

**Control Plane → Integrations**:
- HTTPS для всех внешних интеграций
- API keys/tokens хранятся зашифрованными
- Timeout и retry policies

### 2.2 Firewall Rules (Recommended)

**Control Plane**:
```
Inbound:
  - 8443/tcp (HTTPS API) from users/UI
  - 9443/tcp (gRPC) from agents
  - 5432/tcp (PostgreSQL) from localhost only
  - 6379/tcp (Redis) from localhost only

Outbound:
  - 443/tcp (HTTPS) to GLPI, external APIs
  - 4505-4506/tcp to Salt Master
```

**Agents**:
```
Inbound:
  - 22/tcp (SSH) from bastion only
  - Monitoring ports from Control Plane

Outbound:
  - 9443/tcp to Control Plane
  - 4505-4506/tcp to Salt Master
```

---

## 3. Secrets Management

### 3.1 Хранение секретов

**В Control Plane**:

Все секреты шифруются перед сохранением в БД:

```go
// Encryption key из environment variable или secret manager
encryptionKey := os.Getenv("ENCRYPTION_KEY") // 32 bytes

// AES-256-GCM encryption
encrypted := encrypt(plaintext, encryptionKey)

// Сохранение в БД
db.Exec("INSERT INTO integrations (config) VALUES ($1)", encrypted)
```

**Типы секретов**:
- Integration API keys (GLPI, Salt, etc.)
- Database passwords
- Certificate private keys
- Session encryption keys

### 3.2 Secret Rotation

**Автоматическая ротация**:
- Agent certificates: каждые 90 дней
- API keys: по требованию
- Database passwords: manual rotation

**Процесс ротации сертификата**:
1. Control Plane генерирует новый сертификат за 30 дней до истечения
2. Отправляет новый сертификат агенту в Heartbeat
3. Agent сохраняет оба сертификата (старый и новый)
4. После истечения старого - использует только новый


---

## 4. Multi-Tenancy

### 4.1 Data Isolation

**Database Level**:

Row-level security в PostgreSQL:

```sql
CREATE POLICY tenant_isolation ON agents
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE agents ENABLE ROW LEVEL SECURITY;
```

**Application Level**:

Каждый запрос содержит tenant context:

```go
ctx = context.WithValue(ctx, "tenant_id", user.TenantID)

// Все queries автоматически фильтруются
agents := agentRepo.FindAll(ctx) // WHERE tenant_id = ?
```

### 4.2 Resource Limits

Per-tenant лимиты:

```yaml
tenant_limits:
  max_agents: 1000
  max_jobs_per_hour: 10000
  max_concurrent_jobs: 100
  storage_quota: 100GB
```

---

## 5. Audit Logging

### 5.1 Что логируется

**Все критичные операции**:
- Agent registration/approval/removal
- Job creation/execution/cancellation
- Policy changes
- User login/logout
- Configuration changes
- Integration operations

### 5.2 Формат audit log

```json
{
  "timestamp": "2026-11-11T10:30:00Z",
  "tenant_id": "tenant-uuid",
  "user_id": "user-uuid",
  "action": "agent.approve",
  "resource_type": "agent",
  "resource_id": "agent-uuid",
  "ip_address": "10.0.1.5",
  "details": {
    "hostname": "web-01.example.com",
    "previous_status": "pending",
    "new_status": "approved"
  },
  "result": "success"
}
```

### 5.3 Хранение и retention

- Audit logs хранятся в PostgreSQL (таблица audit_log)
- Индексы по: timestamp, tenant_id, user_id, action
- Retention: 90 дней (configurable)
- Автоматический экспорт в SIEM (future)

---

### 5.4 Независимый контур хранения аудита (TO-BE, baseline 2026-12)

Хеш-цепочка внутри основной БД не является достаточной гарантией: она защищает от незаметного изменения записей,
но не от потери или компрометации самой БД. Требуется независимый контур:

- append-only таблица с запретом UPDATE/DELETE для роли приложения (права + триггеры);
- периодическая выгрузка подписанных батчей во внешнее защищённое хранилище (S3 Object Lock/WORM или отдельный
  журнал) с проверкой целостности при чтении;
- независимый ключ подписи/хеширования, хранимый вне основной БД;
- проверка восстановления аудита входит в restore-drill.

Конкретный WORM-механизм — открытый вопрос O-03 ([../ARCHITECTURE_BASELINE.md](../ARCHITECTURE_BASELINE.md)); до его
решения действует базовый вариант: append-only + хеш-цепочка + внешний архив.

## 6. Input Validation & Injection Prevention

### 6.1 API Input Validation

Все входящие данные валидируются:

```go
type CreateJobRequest struct {
    JobType    string   `json:"job_type" validate:"required,oneof=salt.cmd.run"`
    TargetIDs  []string `json:"target_ids" validate:"required,min=1,max=100,dive,uuid"`
    Payload    map[string]interface{} `json:"payload" validate:"required"`
}
```

### 6.2 SQL Injection Prevention

Используем parameterized queries:

```go
// ✅ Good
db.Query("SELECT * FROM agents WHERE id = $1", agentID)

// ❌ Bad (никогда так не делаем)
// db.Query(fmt.Sprintf("SELECT * FROM agents WHERE id = '%s'", agentID))
```

### 6.3 Command Injection Prevention

Salt commands валидируются перед выполнением:

```go
// Whitelist разрешенных Salt modules
allowedModules := []string{"cmd.run", "service.restart", "pkg.install"}

// Validation
if !contains(allowedModules, job.SaltModule) {
    return errors.New("module not allowed")
}
```

---

## 7. Security Best Practices

### 7.1 Deployment

- **Не использовать default passwords**
- **Включить TLS для всех соединений**
- **Firewall rules для ограничения доступа**
- **Regular security updates**
- **Мониторинг security events**

### 7.2 Development

- **Dependency scanning** (Dependabot, Snyk)
- **SAST** (Static Application Security Testing)
- **Secret scanning** в git commits
- **Security code reviews**
- **Penetration testing** перед major releases

### 7.3 Incident Response

**В случае компрометации**:

1. **Немедленно**:
   - Отозвать скомпрометированные сертификаты
   - Сбросить API keys
   - Заблокировать подозрительные IP

2. **Расследование**:
   - Анализ audit logs
   - Определение масштаба инцидента
   - Сбор доказательств

3. **Восстановление**:
   - Ротация всех credentials
   - Обновление security patches
   - Усиление мониторинга

4. **Post-mortem**:
   - Документирование инцидента
   - Улучшение процессов
   - Обновление runbooks
