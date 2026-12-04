# Technical Context — Observed Stack & Repository

## 1. Текущий стек (подтверждён архивом)

### Control Plane
- Module: `github.com/ai-devops/control-plane`
- `go 1.26.0`
- Chi v5, pgx/v5, gRPC/protobuf, OpenTelemetry, bcrypt, HTML templates.
- Path: `control-plane-go/`.

### Agent
- Module: `github.com/ai-devops/infra-agent`
- `go 1.26.0`
- gopsutil, gRPC client, protobuf, OpenTelemetry, YAML config.
- Path: `infra-agent-go/`.

### Deployment
- PostgreSQL 15 Alpine, Redis 7 Alpine, Control Plane, Prometheus, Grafana, Loki, OTel Collector, Jaeger, Portainer.
- Path: `go-deployment/`.
- Compose не содержит отдельного Agent service в просмотренной конфигурации; сборка/установка Agent отдельная.

### Protocols
- REST API prefix `/api/v1`.
- Исходный контракт gRPC AgentService находится в `control-plane-go/api/proto/agent.proto`. Скрипты генерации обновляют обе копии Go-кода. [Проверки и генерация](../docs/development/TEST_PLAN.md#генерация-grpc-кода)
- Перед расширением проверять фактические routes и middleware.

## 2. Observed layout
```text
control-plane-go/
  cmd/server/
  internal/api/rest/
  internal/api/grpc/
  internal/auth/
  internal/database/
  internal/telemetry/
  internal/tlsconfig/
  templates/
  migrations/

infra-agent-go/
  cmd/agent/
  internal/client/
  internal/commands/
  internal/config/
  internal/discovery/
  internal/executor/
  internal/identity/
  internal/registration/
  internal/telemetry/
  pkg/proto/

go-deployment/
  docker-compose.yml
  configs/init-db.sql
  configs/migrations/

docs/
memory-bank/
pki/
tests/
```

## 3. Важные особенности
- Control Plane пока не оформлен как законченный modular monolith с отдельными domain packages.
- Agent содержит отдельный command processor/executor.
- Есть legacy REST command polling параллельно gRPC lifecycle.
- gRPC `ReportInventory` содержит TODO на сохранение inventory.
- Наличие Redis в Compose/config не доказывает использование в бизнес-логике.
- `docs/database/schema.md` не считать точной схемой БД без сверки с init SQL, migrations и queries.

## 4. Целевой стек (решение, не утверждение о реализации)
- Go Control Plane и Go Agent.
- PostgreSQL как основная доменная БД.
- Redis для обоснованных cache/queue use cases.
- Provider adapters: Trivy, OpenBao, Passbolt, Wazuh, Zabbix, SaltStack, MeshCentral, OTel, VMware, Docker, Kubernetes, SNMP.
- On-premise deployment.
- Modular monolith как ближайшая архитектурная цель.
- AI provider abstraction; AI не имеет прямого shell-доступа.

## 5. Build / test
Оба Go modules требуют Go 1.26.0 по `go.mod`. Проверяй установленную версию.
```bash
cd control-plane-go && go test ./...
cd infra-agent-go && go test ./...
```
Не сообщай `tests passed`, если команды не запускались на совместимой версии Go.
