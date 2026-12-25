# Потоки данных в системе

- status: mixed (AS-IS ниже; TO-BE — в разделе «Потоки TO-BE»)
- applies_to: strategy-2027
- last_verified: 2026-12-25

## Потоки TO-BE (strategy-2027)

1. **Пользователь → провайдер:** UI/API → проверка компании и прав → адаптер провайдера (API/SDK/CLI/MCP) →
   ответ → аудит. Прямых обращений UI к продуктам нет.
2. **Устройство → провайдеры:** UnifiedOps Agent выполняет bootstrap, получает подписанную политику и ставит
   оригинальные агенты; далее телеметрия идёт в свои продукты (MeshCentral, Zabbix, Wazuh), а не в БД UnifiedOps.
3. **Сигнал → инцидент → действие:** событие провайдера → нормализованный инцидент → тикет в Service Desk →
   действие (RMM/автоматизация) → проверка результата → запись в документацию → аудит.
4. **Данные:** UnifiedOps хранит только организации, политики, права, внутренние идентификаторы, связи, аудит и
   служебные данные. Метрики, логи, заявки и события остаются у провайдеров и читаются по запросу.
5. **Общая инфраструктура:** все обращения к БД/кэшу/объектному хранилищу идут через учётные записи с изоляцией;
   см. [SHARED_INFRASTRUCTURE.md](SHARED_INFRASTRUCTURE.md).

## 1. Agent Registration Flow

### Цель
Регистрация нового агента в системе с установкой mTLS соединения.

### Участники
- Infra Agent
- Control Plane (gRPC Server)
- PostgreSQL
- Certificate Authority

### Последовательность

```
┌──────────────┐         ┌─────────────────┐         ┌──────────┐
│ Infra Agent  │         │ Control Plane   │         │   DB     │
└──────┬───────┘         └────────┬────────┘         └────┬─────┘
       │                          │                       │
       │ 1. Generate CSR          │                       │
       │─────────────────────────>│                       │
       │                          │                       │
       │                          │ 2. Create agent       │
       │                          │      (status=pending) │
       │                          │──────────────────────>│
       │                          │                       │
       │ 3. RegisterResponse      │                       │
       │    (agent_id, pending)   │                       │
       │<─────────────────────────│                       │
       │                          │                       │
       │ 4. Periodic Heartbeat    │                       │
       │─────────────────────────>│                       │
       │    (check approval)      │                       │
       │                          │                       │
       │      [Admin approves via UI/API]                 │
       │                          │                       │
       │                          │ 5. Update status      │
       │                          │      (approved)       │
       │                          │──────────────────────>│
       │                          │                       │
       │                          │ 6. Sign certificate   │
       │                          │                       │
       │ 7. HeartbeatResponse     │                       │
       │    (certificate)         │                       │
       │<─────────────────────────│                       │
       │                          │                       │
```

### Детали реализации

**RegisterRequest (gRPC)**:
```protobuf
message RegisterRequest {
  string hostname = 1;
  string platform = 2;
  string architecture = 3;
  string version = 4;
  string csr = 5;
  map<string, string> metadata = 6;
}

message RegisterResponse {
  string agent_id = 1;
  string status = 2;  // pending, approved, rejected
  string certificate = 3;  // empty if pending
  string message = 4;
}
```

**Database Record**:
```sql
INSERT INTO agents (id, tenant_id, hostname, platform, status, csr, registered_at)
VALUES ($1, $2, $3, $4, 'pending', $5, NOW());
```

---

## 2. Heartbeat Flow

### Цель
Поддержание связи между агентом и Control Plane, обмен статусом и конфигурацией.

### Периодичность
Каждые 30 секунд (конфигурируемо)

### Данные в Heartbeat

**Request**:
```protobuf
message HeartbeatRequest {
  string agent_id = 1;
  string status = 2;  // healthy, degraded, unhealthy
  map<string, string> metrics = 3;
  repeated string active_components = 4;
  int64 timestamp = 5;


---

## 3. Inventory Collection Flow

### Цель
Сбор и синхронизация данных об инфраструктуре.

### Периодичность
Каждый час (конфигурируемо) или по запросу

### Данные инвентаризации

**InventoryReport (gRPC)**:
```protobuf
message InventoryReport {
  string agent_id = 1;
  Hardware hardware = 2;
  OperatingSystem os = 3;
  repeated NetworkInterface network = 4;
  repeated Package packages = 5;
  repeated Service services = 6;
  int64 collected_at = 7;
}

message Hardware {
  string manufacturer = 1;
  string model = 2;
  string serial_number = 3;
  int32 cpu_count = 4;
  string cpu_model = 5;
  int64 memory_total = 6;
}
```

---

## 4. Job Execution Flow

### Цель
Выполнение задания на удаленных хостах через Salt.

### Типы заданий
- Command execution
- Package management
- Service management
- File operations
- State apply

### API эндпоинт

**POST /api/v1/jobs**
```json
{
  "job_type": "salt.cmd.run",
  "target_type": "agent_ids",
  "target_ids": ["agent-uuid-1", "agent-uuid-2"],
  "payload": {
    "command": "systemctl restart nginx"
  },
  "approval_required": true
}
```

### Статусы выполнения

- `pending` - задание создано
- `queued` - в очереди Redis
- `running` - выполняется
- `completed` - успешно завершено
- `failed` - завершено с ошибкой
- `cancelled` - отменено

---

## 5. AI Investigation & Remediation Flow (Future)

### Цель
Автоматический анализ проблем и предложение решений.

### Триггеры
- Alert от Prometheus/Loki
- Manual investigation request
- Scheduled health checks

### Этапы

1. **Observe** - получение alert
2. **Collect Context** - сбор метрик, логов, inventory
3. **Analyze** - отправка в HolmesGPT/Ollama
4. **Generate Plan** - создание плана remediation
5. **Approval** - (если требуется) утверждение человеком
6. **Execute** - выполнение через Salt
7. **Verify** - проверка результата
8. **Report** - фиксация результата

### Context gathering

```json
{
  "alert": {
    "name": "HighMemoryUsage",
    "severity": "warning",
    "labels": {"host": "web-01"}
  },
  "metrics": {
    "memory_used_percent": 95,
    "top_processes": [...]
  },
  "logs": {
    "recent_errors": [...]
  },
  "inventory": {
    "os": "Ubuntu 22.04",
    "memory_total": "16GB",
    "services": [...]
  }
}
```

### Remediation plan example

```json
{
  "root_cause": "Memory leak in application process",
  "confidence": 0.85,
  "remediation_steps": [
    {
      "action": "restart_service",
      "service": "myapp",
      "reason": "Clear memory leak"
    },
    {
      "action": "verify",
      "check": "memory_usage < 80%",
      "timeout": "5m"
    }
  ],
  "rollback_plan": [...]
}
```

}
```

**Response**:
```protobuf
message HeartbeatResponse {
  string status = 1;  // ok, reconfigure, shutdown
  ConfigUpdate config_update = 2;
  repeated string pending_jobs = 3;
  int64 server_time = 4;
}
```
