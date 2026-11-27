# UnifiedOps — Implementation Baseline

## Target architecture
Start with a modular monolith in the existing Go Control Plane. Preserve Agent and protocol where safe. Introduce module boundaries incrementally.

## Logical components
- **Control Plane:** API, identity, authorization, domain services, policies, jobs, approvals, audit.
- **Agent:** endpoint inventory, telemetry, limited local operations, secure enrollment and updates.
- **Gateway:** local infrastructure API integrations and discovery where endpoint Agent is not appropriate.
- **Providers:** Trivy, OpenBao, Passbolt, Wazuh, Zabbix, SaltStack, MeshCentral, VMware, Docker, Kubernetes, SNMP.
- **PostgreSQL:** canonical domain state.
- **Redis:** only for justified cache/ephemeral queue needs; durable jobs must not exist only in Redis.
- **Observability:** existing OTel/Prometheus/Grafana/Loki/Jaeger stack.

## Dependency direction
`HTTP/gRPC handlers → application services → domain interfaces`

`Provider adapters → domain/provider interfaces`

Domain packages must not import HTTP handlers, vendor SDKs or infrastructure-specific clients.

## Initial implementation order
1. Security and repository baseline.
2. Canonical migrations and schema inventory.
3. Tenant/org authorization service and tests.
4. Asset and relationship model.
5. Event envelope and provider registry.
6. Agent inventory persistence.
7. Docker inventory provider.
8. Trivy scan workflow and findings normalization.
9. Secret reference model and OpenBao adapter.
10. Typed job/approval framework.
11. SaltStack provider.
12. Service Desk, owner dashboard and AI.

## Data constraints
- Each asset has stable internal UUID and typed kind.
- External IDs are unique within provider/tenant/scope, not assumed globally unique.
- Store observed_at and last_seen_at.
- Distinguish current state from historical observations.
- Model relationships explicitly and validate relation types.
- Findings are scan observations, not just CVE master records.
- Store/reference SBOM artifacts; avoid unbounded JSON blobs for query-critical fields.
- Secret values never enter the domain DB.

## Job contract
Job includes ID, tenant, requester, operation type/version, typed args, target references, policy decision, approval, idempotency key, created/expires timestamps, status transitions, execution identity, result reference and audit correlation ID.

## Reliability
Provider failure must not block unrelated modules. Jobs are durable and idempotent. Retries are bounded. Provider health and last successful sync are visible. Stale data is labeled stale, not healthy. Agent does not execute expired dangerous tasks. Backup/restore includes DB, config and vault recovery material with separate key handling.
