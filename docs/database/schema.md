# Database Schema

## Overview

PostgreSQL 15+ с использованием UUID для primary keys и Row-Level Security для multi-tenancy.

---

## Core Tables

### tenants

Организации/команды в системе.

```sql
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) UNIQUE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    settings JSONB DEFAULT '{}',
    
    -- Limits
    max_agents INTEGER DEFAULT 1000,
    max_jobs_per_hour INTEGER DEFAULT 10000,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    CONSTRAINT tenants_status_check CHECK (status IN ('active', 'suspended', 'deleted'))
);

CREATE INDEX idx_tenants_slug ON tenants(slug);
CREATE INDEX idx_tenants_status ON tenants(status);
```

### users

Пользователи системы.

```sql
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    
    username VARCHAR(255) NOT NULL,
    email VARCHAR(255) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    
    full_name VARCHAR(255),
    role VARCHAR(50) NOT NULL DEFAULT 'viewer',
    
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    last_login TIMESTAMP,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    CONSTRAINT users_username_tenant_unique UNIQUE (tenant_id, username),
    CONSTRAINT users_email_tenant_unique UNIQUE (tenant_id, email),
    CONSTRAINT users_role_check CHECK (role IN ('admin', 'operator', 'viewer')),
    CONSTRAINT users_status_check CHECK (status IN ('active', 'suspended', 'deleted'))
);

CREATE INDEX idx_users_tenant_id ON users(tenant_id);
CREATE INDEX idx_users_username ON users(username);
```

### agents

Зарегистрированные агенты.

```sql
CREATE TABLE agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    
    -- Identity
    hostname VARCHAR(255) NOT NULL,
    ip_address INET,
    
    -- Platform info
    platform VARCHAR(50) NOT NULL,
    architecture VARCHAR(50) NOT NULL,
    os_name VARCHAR(255),
    os_version VARCHAR(255),
    
    -- Agent info
    agent_version VARCHAR(50) NOT NULL,
    
    -- Status
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    last_heartbeat TIMESTAMP,
    
    -- Registration
    csr TEXT,
    certificate TEXT,
    certificate_expires_at TIMESTAMP,
    registered_at TIMESTAMP NOT NULL DEFAULT NOW(),
    approved_at TIMESTAMP,
    approved_by UUID REFERENCES users(id),
    
    -- Hardware basics
    cpu_count INTEGER,
    memory_total BIGINT,
    
    -- Metadata
    tags TEXT[] DEFAULT '{}',
    metadata JSONB DEFAULT '{}',
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    CONSTRAINT agents_status_check CHECK (status IN ('pending', 'approved', 'rejected', 'offline', 'deleted'))
);

CREATE INDEX idx_agents_tenant_id ON agents(tenant_id);
CREATE INDEX idx_agents_hostname ON agents(hostname);
CREATE INDEX idx_agents_status ON agents(status);
CREATE INDEX idx_agents_last_heartbeat ON agents(last_heartbeat);


### inventory

Данные инвентаризации агентов.

```sql
CREATE TABLE inventory (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    
    inventory_type VARCHAR(50) NOT NULL DEFAULT 'full',
    
    -- Data
    hardware JSONB,
    operating_system JSONB,
    network_interfaces JSONB,
    packages JSONB,
    services JSONB,
    
    -- Sync status
    synced_to_glpi BOOLEAN DEFAULT FALSE,
    glpi_computer_id INTEGER,
    
    collected_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_inventory_agent_id ON inventory(agent_id);
CREATE INDEX idx_inventory_collected_at ON inventory(collected_at);
```

### jobs

Задания для выполнения.

```sql
CREATE TABLE jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    
    job_type VARCHAR(100) NOT NULL,
    target_type VARCHAR(50) NOT NULL,
    target_ids UUID[],
    
    payload JSONB NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    
    scheduled_at TIMESTAMP,
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    
    target_count INTEGER DEFAULT 0,
    success_count INTEGER DEFAULT 0,
    failed_count INTEGER DEFAULT 0,
    
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    CONSTRAINT jobs_status_check CHECK (status IN ('pending', 'running', 'completed', 'failed', 'cancelled'))
);

CREATE INDEX idx_jobs_tenant_id ON jobs(tenant_id);
CREATE INDEX idx_jobs_status ON jobs(status);

-- Row-level security
ALTER TABLE jobs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON jobs
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
```

### job_executions

Выполнения заданий на конкретных агентах.

```sql
CREATE TABLE job_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    
    stdout TEXT,
    stderr TEXT,
    exit_code INTEGER,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_job_executions_job_id ON job_executions(job_id);
CREATE INDEX idx_job_executions_agent_id ON job_executions(agent_id);
```

### policies

Политики и правила.

```sql
CREATE TABLE policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    
    name VARCHAR(255) NOT NULL,
    description TEXT,
    policy_type VARCHAR(50) NOT NULL,
    rules JSONB NOT NULL,
    enabled BOOLEAN DEFAULT TRUE,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_policies_tenant_id ON policies(tenant_id);

-- Row-level security
ALTER TABLE policies ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON policies
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
```

### audit_log

Журнал хранит тип и время события, исполнителя, действие, результат, ресурс и контекст запроса. Для событий агента Control Plane заполняет `tenant_id` по записи агента, если он ещё не задан. Чтение через REST проверяет tenant события и доступ к агенту в его текущей организации.

Миграция `027` переводит журнал в режим исторического снимка: внешние ключи на `agents`, `tenants` и `users` снимаются, поэтому удаление агента или пользователя больше не очищает ссылки в записях, а удаление tenant не удаляет их каскадно. Прежнее поведение и функция `cleanup_old_audit_logs()` относятся к схеме `026` и ниже. Автоматическая очистка старых записей после `027` не выполняется: срок хранения задаёт отдельный согласованный процесс.

Индекс по `(agent_id, timestamp DESC)` ускоряет выдачу событий агента. Дополнительные индексы покрывают время, тип события, исполнителя, ресурс и результат.

Новые базы получают эту схему из `init-db.sql`. Для существующих баз используется миграция `010`, затем `027` из каталога `go-deployment/configs/migrations`. [Начальная схема](../../go-deployment/configs/init-db.sql) · [Миграция 010](../../go-deployment/configs/migrations/010_align_audit_log.sql) · [Миграция 027](../../go-deployment/configs/migrations/027_audit_persistence.sql) · [Обновление журнала аудита](../../go-deployment/README.md#обновление-журнала-аудита) · [Персистентность аудита](../../go-deployment/README.md#персистентность-аудита-027)

### audit_events и audit_outbox

Таблицы персистентности аудита из миграции `027`. `audit_events` хранит неизменяемое событие: версию схемы, идентификаторы события, корреляции и операции, тип и идентификатор исполнителя, tenant и организацию, цель, действие, результат, причину, источник, ограниченные метаданные и время записи. Идентичность — исторический снимок: живых внешних ключей на `tenants`, `users` и `agents` нет, поэтому событие переживает удаление объекта. Ограничения проверяют версию схемы, формат UUID версии 4, совместимость результата с причиной, допустимые действия и размер `metadata` до 256 байт.

`audit_outbox` ставит событие в очередь доставки со состояниями `pending`, `leased` и `retry`. Состояния «доставлено» нет, пока не появится независимая проверка доставки. Триггер `enqueue_audit_event()` создаёт ровно одну строку очереди на каждое событие; повторная вставка того же `event_id` завершается ошибкой `23505` и не превращается в успех. Индекс `(tenant_id, occurred_at DESC, event_id)` обслуживает выдачу по tenant, индекс `(state, next_attempt_at)` — планирование очереди.

Роль приложения `unifiedops_app` получает только колоночный `INSERT` в обе таблицы; `SELECT`, `UPDATE` и `DELETE` ей не выдаются, а функция триггера недоступна для `EXECUTE`. Схема опережает код: писателя и API чтения аудита в `027` нет. [Миграция 027](../../go-deployment/configs/migrations/027_audit_persistence.sql) · [Роль пилота](../../go-deployment/ops/pilot-role.sql)

### agent_inventory

PostgreSQL хранит один снимок на агента. `collected_at` задаёт агент, `received_at` фиксирует сервер. JSONB содержит отчёт gRPC, а отдельные `tenant_id` и `organization_id` фиксируют область доступа на момент получения. Чтение требует совпадения с текущей принадлежностью агента. Снимок удаляется вместе с агентом. Новая база получает таблицу из `init-db.sql`, существующая применяет миграцию `012`. [Миграция 012](../../go-deployment/configs/migrations/012_agent_inventory.sql)

### inventory_assets и inventory_relationships

Таблицы содержат граф хостов, служб и установленных пакетов. Триггер обновляет граф вместе с принятой записью `agent_inventory`. Уникальный индекс связывает идентичность актива с агентом, tenant, организацией, источником и типом. Составные внешние ключи разрешают связь только между активами одного агента и области доступа.

Поле `observed_at` показывает время фактического сбора актива, `received_at` — время приёма отчёта, а `retired_at` — время, когда сервер впервые установил выбытие. При повторном обнаружении актив возвращается с прежним UUID. Строки графа удаляются вместе с агентом. [Миграция 013](../../go-deployment/configs/migrations/013_agent_asset_graph.sql) · [Решение ADR-0004](../../memory-bank/decisions/ADR-0004-agent-asset-graph.md)

Источник `docker` добавляет активы движка, контейнеров и образов. Контейнеры и образы получают UUID по исходному ID Docker в области данного агента и организации. У образа хранятся отдельно ID конфигурации, теги и digest репозиториев. Сбор согласуется с графом атомарно со снимком. При недоступном сборе остаются предыдущие наблюдения. [Миграция 014](../../go-deployment/configs/migrations/014_docker_asset_graph.sql)

Активы `network_interface` принадлежат источнику `agent`. Идентичность интерфейса включает его имя и область агента. Связь `has_network_interface` указывает от хоста к интерфейсу. При смене имени появляется новый актив. [Миграция 018](../../go-deployment/configs/migrations/018_network_interface_assets.sql)

Частичный индекс по tenant, времени наблюдения и UUID обслуживает упорядоченные страницы активного каталога. [Миграция 019](../../go-deployment/configs/migrations/019_asset_catalog_index.sql)

Источник `vmware` хранит один отчёт vCenter для агента-шлюза. UUID vCenter входит в ключи всех объектов этого источника в пределах tenant и организации шлюза. Наблюдение связывает vCenter с видимыми ESXi-хостами и ВМ. Размещение ВМ обновляется по известному Managed Object ID хоста, а предыдущая связь удаляется. [Миграция 020](../../go-deployment/configs/migrations/020_vmware_asset_graph.sql) · [Решение ADR-0005](../../memory-bank/decisions/ADR-0005-vmware-inventory-gateway.md)

Источник `snmp` сохраняет устройство и интерфейсы в области агента-шлюза. Идентичность устройства основана на SNMP engine ID. У интерфейса к ключу добавляется `ifIndex`. Пропуск источника сохраняет прежнее наблюдение с его timestamp. Успешный пустой сбор завершает наблюдения интерфейсов. [Миграция 022](../../go-deployment/configs/migrations/022_snmp_asset_graph.sql)

### trivy_image_scans

Таблица содержит последний импорт для каждого Docker-образа. Строка принадлежит активу по внешнему ключу. Сохраняются проверенный digest, времена сканирования и импорта, оператор и нормализованный список находок. Старые или недоступные активы скрываются через тот же запрос области доступа, что и инвентарь. [Миграция 016](../../go-deployment/configs/migrations/016_trivy_image_scans.sql)

### trivy_image_sboms

Последний нормализованный CycloneDX SBOM каждого Docker-образа. Хранятся проверенный digest, версия CycloneDX, время генерации, время импорта, пользователь и массив компонентов. При удалении актива удаляется его SBOM. Чтение требует актуального Docker-актива в текущей области агента. [Миграция 021](../../go-deployment/configs/migrations/021_trivy_image_sboms.sql)

### trivy_image_exceptions

История временных исключений Docker-образов. Ключ находки включает идентификатор уязвимости, пакет, установленную версию, класс и экосистему. Каждое решение сохраняет причину, срок, автора и данные отзыва. Изменения сериализуются блокировкой строки актива. Сводка использует текущие неотозванные решения до истечения их срока. [Миграция 023](../../go-deployment/configs/migrations/023_trivy_image_exceptions.sql)

### trivy_host_scans

Последний принятый отчёт Trivy для актива `host`. Отчёт связан с выбранным агентом и его текущей областью через актив. Хранятся нормализованные находки, источник и количество пакетов, SHA-256 отсортированных кортежей имени, версии и архитектуры и время исходного снимка. При чтении Control Plane сверяет отпечаток с текущим набором пакетов. [Миграция 024](../../go-deployment/configs/migrations/024_trivy_host_scans.sql)

### integrations

Настройки интеграций.

```sql
CREATE TABLE integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    
    integration_type VARCHAR(50) NOT NULL,
    name VARCHAR(255) NOT NULL,
    config JSONB NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    
    last_sync TIMESTAMP,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_integrations_tenant_id ON integrations(tenant_id);

-- Row-level security
ALTER TABLE integrations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON integrations
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
```

CREATE INDEX idx_agents_tags ON agents USING GIN(tags);

-- Row-level security
ALTER TABLE agents ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON agents
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
```
