# System Patterns — Architecture & Engineering Rules

## 1. Current vs target
**Current:** один Go Control Plane с REST handlers, gRPC server, auth, database и templates; отдельный Go Agent с gRPC client, discovery, telemetry и command processor; PostgreSQL и Docker Compose. Полная UnifiedOps domain model ещё не подтверждена.

**Target:** modular monolith Control Plane, явные domain modules и ports/adapters, Unified Asset/Relationship/Event model, local Gateway для infrastructure APIs, Agent для endpoint collection и ограниченных действий, Providers для внешних продуктов, единый UI с role-specific views.

Не создавать микросервисы до измеримой необходимости.

## 2. Целевые границы Control Plane
- `identity`: users, groups, IdPs, sessions.
- `authorization`: roles, permissions, scopes, policy evaluation.
- `organizations`: tenants, organizations, departments.
- `inventory`: assets, discovery, software, hardware.
- `relationships`: typed relations.
- `events`: normalized events and correlation.
- `monitoring`: metrics/logs/traces/alerts references.
- `security`: scans, findings, risk, policies, exceptions.
- `patching`: update recommendations and workflows.
- `secrets`: references and vault provider abstraction.
- `servicedesk`: tickets, comments, attachments, SLA.
- `automation`: jobs and execution providers.
- `approvals`: approval workflows.
- `providers`: registry, capabilities, health, config.
- `audit`: append-only audit interface.
- `notifications`: email/webhook/etc.
- `ai`: context, tool registry, diagnostics.

Пакеты вводить постепенно, не перемещать весь код разом.

## 3. Asset model
Канонические сущности: Asset; Endpoint/Server/VM/Network Device/Docker Host; Container/Image; Software Package; Application; Business Service; User/Organization/Department; Certificate; Vulnerability Finding; Ticket/Alert/Event; Secret Reference; Job/Approval.

Связи типизированные и валидируемые. Для imported objects хранить provenance: provider, external ID, observed_at, last_seen_at, source version, sync status и confidence.

## 4. Provider pattern
Provider — адаптер внешней системы; Agent — локальный компонент.
Provider capabilities: version, capabilities discovery, health check, config validation, scoped credentials, timeout/retry, rate limit, normalized errors, audit, sync cursor/checkpoint.

Domain services не импортируют vendor SDK напрямую. Vendor DTO нормализуется на границе adapter.

## 5. Job lifecycle
Статусы: `queued`, `approved`, `dispatched`, `running`, `succeeded`, `failed`, `cancelled`, `expired`, `verification_failed`.

Job содержит tenant, requester, operation type/version, typed args, targets, policy decision, approval, idempotency key, deadline, execution identity, result reference и correlation ID. Повторная доставка не должна повторять опасное действие.

## 6. Execution security
Control Plane аутентифицирует, авторизует, проверяет scope/policy и approval. Подписанное ограниченное задание доставляется Agent/Provider. Executor повторно проверяет подпись, срок, target и operation. Результат проверяется и аудируется.

LLM не имеет прямого shell, SQL, Docker socket или vault root access.

## 7. Security findings
Finding — результат конкретного scan, а не просто глобальная запись CVE. Связывать scan, asset/image/package, vulnerability ID, installed/fixed version, advisory source, observed_at, status и remediation. Risk учитывает exploit intelligence, exposure, business criticality, fix availability и confidence. Источники и timestamps обязательны.

## 8. Secrets
UnifiedOps хранит secret reference, metadata, policy mapping и audit. Vault provider хранит value. Выдача минимальна по времени и scope. Secret value не попадает в logs, traces, tickets, AI context или domain DB. Break-glass имеет независимую identity/recovery и post-use rotation.

## 9. Multi-tenancy
Явно определять tenant ownership, organization ownership, global data и sharing rules. Не добавлять tenant_id механически. Проверять scope в каждом use case; UI checks не заменяют backend authorization.

## 10. Observability
Операция содержит request ID, trace/correlation ID, actor, tenant/resource scope, operation, duration и outcome. Не записывать секреты. Dashboard показывает freshness и source.
