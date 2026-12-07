# 🚀 AI-DevOps Platform - Go Deployment

## Quick Start

### 1. Build and Start

Set `UNIFIEDOPS_DB_PASSWORD` and `UNIFIEDOPS_GRAFANA_PASSWORD` in the environment you use for Docker Compose. Compose requires both values. For a fresh installation in Bash, enter the passwords without echoing them.

```bash
read -rs -p 'PostgreSQL password: ' UNIFIEDOPS_DB_PASSWORD; printf '\n'
read -rs -p 'Grafana administrator password: ' UNIFIEDOPS_GRAFANA_PASSWORD; printf '\n'
export UNIFIEDOPS_DB_PASSWORD UNIFIEDOPS_GRAFANA_PASSWORD
```

For an existing PostgreSQL volume, supply the database role's current password. To rotate it, connect to PostgreSQL and use `\password aidevops` during a maintenance window, update the deployment environment, and recreate Control Plane. Grafana uses its environment password when initializing a new data directory. Change the password for an existing Grafana administrator through Grafana.

```bash
docker compose -f go-deployment/docker-compose.yml up -d --build
```

### 2. Check Status
```bash
docker compose -f go-deployment/docker-compose.yml ps
docker compose -f go-deployment/docker-compose.yml logs -f control-plane
```

### 3. Access Services
- **Go Control Plane HTTPS** → `https://localhost:8444`
- **Go Control Plane gRPC**: localhost:9444
- **Prometheus**: http://localhost:9091
- **Grafana**: http://localhost:3001
- **PostgreSQL**: localhost:5433

### 4. Test
```bash
curl --cacert pki/ca/ca.pem https://localhost:8444/health
```

---

## Схема PostgreSQL и порядок обновления

Для новой базы Docker Compose загружает [актуальную схему](configs/init-db.sql). Для существующей базы применяйте через `psql` нужные SQL-файлы из [каталога миграций](configs/migrations) по возрастанию номера. Исторический скрипт `control-plane-go/migrations/007_add_is_primary_to_user_organizations.sql` сохранён для справки. Поле `is_primary` на поддерживаемом пути добавляет миграция `009`.

Если база уже поддерживает снимки агента (миграция `012`), следующий блок обновляет граф активов, хранение ключей, отчёты Trivy и начальную учётную запись, затем добавляет в граф локальные интерфейсы, VMware и SNMP. Сделайте [резервную копию](../docs/database/backup-restore.md), остановите Control Plane и выполните из корня репозитория в Bash.

```bash
(
  set -e
  for migration in go-deployment/configs/migrations/0{13,14,15,16,17,18,19,20,21,22,23,24}_*.sql; do
    printf 'Applying %s\n' "$migration"
    docker compose -f go-deployment/docker-compose.yml exec -T postgres \
      psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - < "$migration"
  done
)
```

Команда рассчитана на стандартное имя базы `aidevops`. Если уже применены миграции из этого диапазона, начните со следующего номера. При ошибке остановка происходит на текущем файле. Каждый файл фиксирует изменения своей транзакцией. После диагностики продолжите с файла, который завершился ошибкой. Запустите обновлённый Control Plane после успешного применения всех файлов и проверьте `GET /health` и вход администратора.

## Обновление журнала аудита

Для существующей PostgreSQL сделайте резервную копию и остановите Control Plane на время применения миграции. Запустите из корня репозитория.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/010_align_audit_log.sql
```

Миграция поддерживает исходную таблицу `audit_log` из `init-db.sql` и универсальную схему после `008`. При наличии старых таблиц `agent_activity_log` и `activity_log` она переносит записи с исходными UUID и сохраняет сами таблицы под именами с суффиксом `_legacy`. Если старые даты записывались в часовом поясе, отличном от текущего часового пояса сеанса PostgreSQL, задайте исходный часовой пояс сеанса перед запуском. Для новых баз отдельный запуск миграции не требуется. [Скрипт миграции](configs/migrations/010_align_audit_log.sql)

---

## Upgrading agent enrollment

Stop Control Plane and apply migration `011` to an existing database before restarting with the updated binaries. Run from the repository root.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/011_bind_agent_enrollment.sql
```

Fresh databases already contain the new column and index. Existing agent records remain in the database with their approval status and history. After upgrading, provision a distinct client certificate and an organization API key for each agent deployment and approve its new registration. [Agent configuration](../docs/agent/configuration.md#grpc-registration-and-heartbeat)

## Upgrading agent inventory

Apply migration `012` to an existing database before rolling out the updated Control Plane and Agent. Run from the repository root.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/012_agent_inventory.sql
```

Fresh databases already contain the inventory table. [Inventory schema](../docs/database/schema.md#agent_inventory)

## Upgrading the asset graph

Apply migration `013` after `012` before restarting Control Plane with asset graph support. The migration adds the graph tables and reconciles existing snapshots that match each agent's current scope. Run from the repository root.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/013_agent_asset_graph.sql
```

Fresh databases already contain the graph schema. The migration rewrites current inventory rows to build the graph. Use a maintenance window when upgrading a populated inventory. [Schema](../docs/database/schema.md#inventory_assets-и-inventory_relationships)

## Upgrading Docker inventory

Apply migration `014` after `013` before using the Docker collector. The migration extends the existing graph with engine, container and image assets. Run from the repository root.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/014_docker_asset_graph.sql
```

Fresh databases include Docker graph support. Enable collection on a Linux agent by specifying the local Unix socket path. [Agent configuration](../docs/agent/configuration.md#docker-inventory-on-linux)

## Upgrading agent API key storage

Stop Control Plane before applying `015` and restart it with the matching binary. The migration replaces existing plaintext values with SHA-256 digests, preserves existing organization keys, and revokes the old shared bootstrap credential. If the previous database used a custom session time zone for key expiration, use that time zone while applying the migration.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/015_hash_organization_api_keys.sql
```

Fresh databases use hashes from the start. [Agent configuration](../docs/agent/configuration.md#grpc-registration-and-heartbeat)

## Upgrading Trivy image reports

Apply migration `016` after the asset graph migrations to enable image report imports.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/016_trivy_image_scans.sql
```

[Import guide](../docs/security/trivy-image-import.md)

## Creating the first administrator

Start PostgreSQL and Control Plane, then create the first administrator using the installed Control Plane binary. The command accepts a password of 16 to 72 bytes on standard input and records the creation in the audit log. Use a unique username. For a tenant other than the initial one, pass its UUID with `-tenant`.

```bash
read -rs -p 'Administrator password: ' admin_password
printf '\n'
printf '%s\n' "$admin_password" | docker compose -f go-deployment/docker-compose.yml exec -T control-plane \
  ./control-plane bootstrap-admin -username initial-admin -email admin@example.com
unset admin_password
```

For a native installation, set `DATABASE_URL` and pipe the password to `bin/control-plane bootstrap-admin` with the same arguments. Bootstrap stops if the tenant already has an active administrator.

Existing deployments apply migration `017` after `016`. It disables the seeded administrator if its password hash still matches the seed, and ends that account's sessions. If the tenant then has no active administrator, create a new account with a different username.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/017_retire_seed_admin.sql
```

## Добавление локальных интерфейсов в граф

Примените миграцию `018` после `017`. Она строит активы по уже полученным снимкам, которые принадлежат текущим организациям агентов, и сохраняет время исходного наблюдения.

```bash
docker compose -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/018_network_interface_assets.sql
```

[Модель активов](../docs/database/schema.md#inventory_assets-и-inventory_relationships)

## Индекс каталога активов

Примените миграцию `019` после `018`, чтобы PostgreSQL могла использовать индекс для просмотра активных активов по времени наблюдения. При большой таблице создавайте индекс в окно обслуживания. Схема новых баз содержит индекс изначально. [Миграция 019](configs/migrations/019_asset_catalog_index.sql)

## Добавление VMware в граф

Примените миграцию `020` после `019` перед подключением VMware-шлюза. Control Plane и агент используют расширенный контракт снимка. Новая база получает схему VMware автоматически. [Миграция 020](configs/migrations/020_vmware_asset_graph.sql) · [Настройка VMware](../docs/agent/configuration.md#vmware-vcenter-inventory)

## Хранение состава Docker-образов

Примените миграцию `021` после `020` перед обновлением Control Plane. Она добавляет таблицу нормализованных SBOM. [Импорт CycloneDX](../docs/security/trivy-image-import.md#состав-образа-в-cyclonedx)

## Добавление SNMPv3 в граф

Примените миграцию `022` после `021` перед подключением SNMPv3-шлюза. В новой базе схема уже содержит типы SNMP-устройств, интерфейсов и связей. [Миграция 022](configs/migrations/022_snmp_asset_graph.sql) · [Настройка SNMPv3](../docs/agent/configuration.md#snmpv3-device-inventory)

## Временные исключения Trivy

Примените миграцию `023` после `022`, чтобы включить историю исключений и их статусы в сводке Trivy. [Руководство](../docs/security/trivy-image-import.md#временные-исключения-для-находок)

## Отчёты Trivy для хостов

Миграция `024` после `023` добавляет хранение отчётов Trivy rootfs для хоста. Примените её перед обновлением Control Plane. [Импорт отчёта хоста](../docs/security/trivy-host-import.md)

## Backing up PostgreSQL

Use `go-deployment/ops/postgres-snapshot.sh` to create a validated archive and restore it into a new database. [Backup and restore guide](../docs/database/backup-restore.md)

## Services

- **postgres** - PostgreSQL 15
- **redis** - Redis 7
- **control-plane** - Go Control Plane (HTTP + gRPC)
- **prometheus** - Metrics
- **grafana** - Dashboards

---

## Service Accounts

**PostgreSQL**:
- User: aidevops
- Password from `UNIFIEDOPS_DB_PASSWORD`
- Database: aidevops

**Grafana**:
- User: admin
- Initial password from `UNIFIEDOPS_GRAFANA_PASSWORD`

---

## Commands

```bash
# Start
docker-compose up -d

# Rebuild
docker-compose up -d --build

# Logs
docker-compose logs -f control-plane

# Stop
docker-compose down

# Full cleanup
docker-compose down -v
```

---

## Next Steps

1. Test Go Control Plane
2. Connect Go Agent
3. Add Web UI
4. Test end-to-end

---

**Status**: Ready to deploy! 🚀
