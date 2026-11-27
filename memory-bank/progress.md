# Progress — Implementation Status

**Snapshot:** 2026-11-27 archive review. Это инвентаризация кода и документации, не production certification.

| Area | Status | Note |
|---|---|---|
| Go Control Plane | PARTIAL | REST, gRPC, auth, DB, templates |
| Go Agent | PARTIAL | gRPC client, discovery, telemetry, command processor |
| PostgreSQL | PARTIAL | init SQL + migrations; canonical flow unresolved |
| Redis | UNKNOWN/PARTIAL | Compose/config exist; business usage not established |
| Login/session | PARTIAL | local login, bcrypt, DB sessions; hardening needed |
| Global/org RBAC | PARTIAL | role checks exist; audit all routes |
| Multi-tenancy | PARTIAL | tenant fields/filters; gRPC enrollment has default tenant issue |
| Agent registration | PARTIAL | gRPC registration exists; secure identity binding incomplete |
| Heartbeat | PARTIAL | gRPC heartbeat updates last heartbeat |
| Inventory | PARTIAL | discovery exists; gRPC ReportInventory storage TODO |
| OTEL/metrics | PARTIAL | packages/config exist; end-to-end validation needed |
| Web UI | PARTIAL | server templates and agent/settings screens |
| Command execution | BLOCKED | arbitrary shell path unsafe |
| TLS/mTLS | PARTIAL | TLS code exists; flags/defaults and identity binding need hardening |
| Audit | PARTIAL | schema and some calls exist; coverage/integrity incomplete |
| Docker inventory | PLANNED | complete UnifiedOps inventory not confirmed |
| Trivy/SBOM/CVE | PLANNED | integrated product module not confirmed |
| Patch management | PLANNED | workflow not confirmed |
| OpenBao/Passbolt | PLANNED | integration not confirmed |
| Emergency access | PLANNED | implementation not confirmed |
| Wazuh/Zabbix providers | PLANNED | provider registry not confirmed |
| Service Desk | PLANNED/PARTIAL | service management exists; full ticket workflow not confirmed |
| Owner Dashboard | PLANNED | management UX not confirmed |
| AI Operations | PLANNED | safe tool/policy architecture not confirmed |

## Technical debt
Arbitrary shell execution; default agent key; legacy REST client security; gRPC identity/tenant binding; TLS defaults; cookie flags; wildcard CORS; inline Compose credentials; mutable image tags; migration duplication; incomplete audit/security tests; documentation drift.

## Next milestones
0. Security & Repository Baseline.
1. Domain Foundation.
2. Inventory & Docker.
3. Security Analyzer.
4. Secrets & Recovery.
5. Automation & Verification.
6. Service Desk & role-specific UX.
7. AI Assistant.

A status becomes IMPLEMENTED only after code exists, tests cover positive and negative cases, tests actually pass, and docs are updated.
