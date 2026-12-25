# Компоненты системы

- status: historical
- applies_to: до strategy-2027 (AS-IS)
- last_verified: 2026-12-25

> **Исторический документ.** Описывает состояние до перехода на интеграционную архитектуру. Часть описанных
> компонентов (внутренний RMM-функционал, коллекторы агента) выводится из эксплуатации; актуальная архитектура —
> [01-overview.md](01-overview.md), [PROVIDERS.md](PROVIDERS.md), [SHARED_INFRASTRUCTURE.md](SHARED_INFRASTRUCTURE.md),
> [INSTALL_PROFILES.md](INSTALL_PROFILES.md).

## 1. Control Plane

**Технологии**: Go, PostgreSQL, Redis, gRPC, REST API

### Назначение

Центральный компонент платформы, отвечающий за:
- Управление агентами (регистрация, апрув, статус)
- API для внешних клиентов (UI, CLI, интеграции)
- Управление заданиями (job queue, distribution, tracking)
- Хранение состояния системы
- Интеграция с внешними компонентами (GLPI, Salt, OTel)
- Управление политиками и approval workflows
- Multi-tenancy и RBAC

### Архитектура Control Plane

```text
┌────────────────────────────────────────────┐
│          CONTROL PLANE                     │
├────────────────────────────────────────────┤
│                                            │
│  ┌──────────────┐      ┌──────────────┐  │
│  │  REST API    │      │  gRPC Server │  │
│  │  (External)  │      │  (Agents)    │  │
│  └──────┬───────┘      └──────┬───────┘  │
│         │                     │           │
│         └──────────┬──────────┘           │
│                    │                      │
│         ┌──────────▼──────────┐          │
│         │   Business Logic    │          │
│         │                     │          │
│         │  - Agent Manager    │          │
│         │  - Job Manager      │          │
│         │  - Inventory Mgr    │          │
│         │  - Policy Engine    │          │
│         │  - Integration Mgr  │          │
│         └──────────┬──────────┘          │
│                    │                      │
│    ┌───────────────┼───────────────┐     │
│    │               │               │     │
│    v               v               v     │
│ ┌─────┐       ┌────────┐      ┌──────┐ │
│ │ DB  │       │ Redis  │      │ Cert │ │
│ │     │       │ Queue  │      │  CA  │ │
│ └─────┘       └────────┘      └──────┘ │
└────────────────────────────────────────────┘
```

### Ключевые модули

#### 1.1 Agent Manager
- Регистрация новых агентов
- Approval workflow
- Certificate management (выпуск, обновление, отзыв)
- Heartbeat tracking
- Agent status monitoring

#### 1.2 Job Manager
- Создание и планирование заданий
- Job queue (Redis)
- Распределение заданий по агентам
- Tracking выполнения
- Сбор результатов

#### 1.3 Inventory Manager
- Прием данных инвентаризации от агентов
- Синхронизация с GLPI
- История изменений
- Query API для поиска

#### 1.4 Policy Engine
- Проверка соответствия политикам
- Approval workflows
- Audit logging
- Compliance reports

#### 1.5 Integration Manager
- GLPI adapter
- Salt adapter
- OpenTelemetry adapter
- HolmesGPT/Ollama adapter
- Webhook management

### Хранилище данных

**PostgreSQL**:
- Agents registry
- Jobs и job executions
- Inventory snapshots
- Policies
- Audit logs
- Tenants и users


---

## 2. Infra Agent

**Технологии**: Go, gRPC client, YAML config

### Назначение

Легкий агент на каждом хосте, выполняющий роль **Node Controller**:
- Идентификация хоста
- Регистрация в Control Plane
- Периодический heartbeat
- Управление жизненным циклом компонентов (Salt Minion, OTel, GLPI Agent)
- Сбор базовой информации о хосте
- Прием и координация выполнения заданий

### Что НЕ делает агент

❌ Не выполняет произвольные команды напрямую (для этого Salt)
❌ Не собирает метрики/логи сам (для этого OTel)
❌ Не выполняет инвентаризацию в полном объеме (для этого GLPI Agent)

### Архитектура агента

```text
┌────────────────────────────────────────┐
│         INFRA AGENT                    │
├────────────────────────────────────────┤
│                                        │
│  ┌──────────────────────────────┐     │
│  │   Core Components            │     │
│  │                              │     │
│  │  ┌────────────────────────┐  │     │
│  │  │  Identity Module       │  │     │
│  │  │  - Agent ID            │  │     │
│  │  │  - Certificate         │  │     │
│  │  └────────────────────────┘  │     │
│  │                              │     │
│  │  ┌────────────────────────┐  │     │
│  │  │  Heartbeat Module      │  │     │
│  │  │  - Status reporting    │  │     │
│  │  │  - Config updates      │  │     │
│  │  └────────────────────────┘  │     │
│  │                              │     │
│  │  ┌────────────────────────┐  │     │
│  │  │  Inventory Module      │  │     │
│  │  │  - Basic HW/OS info    │  │     │
│  │  └────────────────────────┘  │     │
│  │                              │     │
│  │  ┌────────────────────────┐  │     │
│  │  │  Job Receiver          │  │     │
│  │  │  - Accept jobs         │  │     │
│  │  │  - Coordinate exec.    │  │     │
│  │  └────────────────────────┘  │     │
│  │                              │     │
│  │  ┌────────────────────────┐  │     │
│  │  │  Component Manager     │  │     │
│  │  │  - Install/Update      │  │     │
│  │  │  - Start/Stop/Restart  │  │     │
│  │  │  - Health checks       │  │     │
│  │  └────────────────────────┘  │     │
│  └──────────────────────────────┘     │
│                                        │
│         Managed Components             │
│  ┌────────┐  ┌────────┐  ┌─────────┐ │
│  │  Salt  │  │  OTel  │  │  GLPI   │ │
│  │ Minion │  │ Agent  │  │  Agent  │ │
│  └────────┘  └────────┘  └─────────┘ │
└────────────────────────────────────────┘
```

### Ключевые модули

#### 2.1 Identity Module
- Генерация уникального Agent ID
- CSR (Certificate Signing Request) generation
- Certificate storage
- mTLS connection к Control Plane

#### 2.2 Heartbeat Module
- Периодическая отправка статуса (каждые 30 сек)
- Получение конфигурационных обновлений
- Проверка наличия pending jobs

#### 2.3 Inventory Module
- Сбор базовой информации:
  - Hostname, IP
  - OS type, version
  - CPU, RAM
  - Disk space
  - Network interfaces
- Периодическая отправка в Control Plane

#### 2.4 Job Receiver
- Получение заданий от Control Plane
- Валидация задания
- Делегирование выполнения соответствующему компоненту
- Сбор результатов
- Отправка результатов в Control Plane

#### 2.5 Component Manager
Управляет установкой и жизненным циклом:

**Salt Minion**:
- Auto-install при первом запуске
- Configuration с параметрами из Control Plane
- Health checks
- Restart при падении

**OpenTelemetry Collector**:
- Auto-install
- Dynamic configuration
- Metrics/logs export к Prometheus/Loki

**GLPI Agent**:
- Auto-install
- Periodic inventory runs
- Configuration updates


---

## 3. Integration Layer

### 3.1 GLPI Integration

**Назначение**: CMDB и inventory management

**Функции**:
- Синхронизация inventory данных
- Создание/обновление CI (Configuration Items)
- Linking между агентами и GLPI objects
- Tracking изменений конфигурации

**API используется**:
- GLPI REST API v2
- Inventory injection API

### 3.2 SaltStack Integration

**Назначение**: Remote execution и configuration management

**Функции**:
- Выполнение команд на хостах
- State apply
- Package management
- Service management
- File management

**API используется**:
- Salt REST API (salt-api)
- Event bus для получения результатов

### 3.3 OpenTelemetry Integration

**Назначение**: Сбор метрик, логов и трейсов

**Функции**:
- Агентская установка OTel Collector
- Конфигурация processors и exporters
- Routing к Prometheus и Loki

**Компоненты**:
- OTel Collector на хостах
- OTel Collector centralized (optional)
- Prometheus (metrics backend)
- Loki (logs backend)

### 3.4 HolmesGPT Integration

**Назначение**: AI-анализ проблем

**Функции**:
- Анализ alerts с контекстом (metrics, logs, inventory)
- Root cause analysis
- Remediation suggestions

### 3.5 Ollama Integration

**Назначение**: Локальная LLM для приватных данных

**Функции**:
- Локальный AI inference
- Поддержка различных моделей (llama2, mistral, etc.)
- API совместимый с OpenAI

---

## 4. Database Layer

### PostgreSQL Schema

Основные таблицы (детали в [database/schema.md](../database/schema.md)):

- **tenants** - организации/команды
- **users** - пользователи
- **agents** - зарегистрированные агенты
- **inventory** - snapshot'ы инвентаризации
- **jobs** - задания
- **job_executions** - выполнения заданий
- **policies** - политики
- **audit_log** - аудит всех действий
- **integrations** - настройки интеграций

### Redis

**Job Queue**:
- Очереди заданий по приоритетам
- Dead letter queue для failed jobs

**Cache**:
- Agent heartbeat (TTL 60s)
- Session tokens
- Rate limiting counters

---

## 5. AI Plane (Future)

**Статус**: Планируется в Phase 5

### Компоненты

**HolmesGPT**:
- Investigation engine
- Context gathering
- Root cause analysis

**Ollama**:
- Local LLM inference
- Privacy-friendly AI

**Runbook Engine**:
- Automated remediation playbooks
- Verification steps
- Rollback logic

---

## Взаимодействие компонентов

### Сценарий 1: Agent Registration

```
1. Infra Agent генерирует CSR
2. Отправляет RegisterRequest к Control Plane
3. Control Plane:
   - Создает запись в БД (status=pending)
   - Сохраняет CSR
   - Возвращает agent_id
4. Admin утверждает агента через API/UI
5. Control Plane:
   - Подписывает сертификат
   - Обновляет status=approved
6. Agent получает сертификат при следующем Heartbeat
7. Дальнейшая коммуникация через mTLS
```

### Сценарий 2: Job Execution

```
1. User создает Job через API
2. Control Plane:
   - Валидирует Job
   - Сохраняет в БД
   - Добавляет в Redis queue
3. Job Dispatcher распределяет по агентам
4. Infra Agent получает Job в Heartbeat response
5. Infra Agent делегирует Salt Minion
6. Salt Minion выполняет команду
7. Infra Agent собирает результат
8. Отправляет результат в Control Plane
9. Control Plane обновляет БД
```

### Сценарий 3: Inventory Sync

```
1. Infra Agent собирает базовую info
2. Запускает GLPI Agent
3. GLPI Agent собирает детальную inventory
4. Infra Agent отправляет данные в Control Plane
5. Control Plane:
   - Сохраняет в БД (таблица inventory)
   - Синхронизирует с GLPI через API
6. GLPI обновляет CI в CMDB
```
