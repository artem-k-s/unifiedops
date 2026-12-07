# UnifiedOps Roadmap

Roadmap is dependency-driven, not a calendar promise.

**На 7 декабря 2026 года** — пилотная готовность контура инвентаризации и анализа уязвимостей на тестовом стенде. Ядро этапов 1–2 работает, этап 3 частично реализован, проверки этапа 0 для промышленного развёртывания продолжаются. [Карта возможностей и статусы](../docs/FEATURES.md)

## Phase 0 — Repository & Security Baseline (blocking)
- Determine whether archived `.env` and PEM keys were used.
- Rotate/revoke real credentials and certificates if applicable.
- Exclude local secrets and build artifacts from archives.
- Remove default agent key fallback.
- Keep legacy shell execution disabled. Define typed operations for future remote management.
- Secure gRPC enrollment and agent identity.
- Enforce TLS, session, CORS, CSRF and rate-limit policies.
- Establish audit coverage.
- Use PostgreSQL `psql` and the [canonical migration directory](../go-deployment/README.md#схема-postgresql-и-порядок-обновления).
- Run tests with Go version required by go.mod.
- Document reproducible dev, backup and restore.

Exit: critical blockers fixed and tested.

## Phase 1 — Unified Domain Foundation
Asset/relationship model; tenant/org ownership; normalized event envelope; provider registry; canonical migrations; API conventions and contract tests.

Exit: one source of truth for assets and typed relationships.

## Phase 2 — Inventory & Discovery
Agent inventory; Docker host/container/image discovery; VMware/network providers; software/package inventory; provenance/freshness and reconciliation.

## Phase 3 — Security Analyzer
Trivy provider; image/filesystem/package/IaC scans; SBOM; findings normalization; risk prioritization; update recommendations and exceptions.

## Phase 4 — Secrets & Emergency Access
OpenBao provider; secret references; access requests; Passbolt integration decision; break-glass and recovery tests.

## Phase 5 — Safe Automation
Typed jobs; approvals; maintenance windows; SaltStack provider; idempotency/deadlines/signing/replay protection; result verification and rollback.

## Phase 6 — Service Desk & UX
Employee portal; Admin Workspace; Owner Dashboard; ticket-user-asset-service-event relationships; business-language risk summaries.

## Phase 7 — AI Operations
Context builder; RAG; provider/tool registry; read-only diagnostics; explainable recommendations; action proposals through policy/approval only.

## Cross-cutting
Install/upgrade/backup/restore; observability; RU/EN localization; load tests for target 1000 endpoints / 100 servers; dependency/image pinning and scanning.
