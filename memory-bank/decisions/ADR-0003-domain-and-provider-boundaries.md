# ADR-0003: Unified Domain Model and Provider Boundaries

- Status: Accepted as target; implementation pending
- Date: 2026-11-27

## Decision
- UnifiedOps owns canonical identities for assets, users, services, events, findings, tickets and jobs.
- External systems are providers/adapters, not the canonical domain model.
- Provider DTOs are normalized at the adapter boundary.
- Provider interfaces expose version, capabilities, health, config validation, timeout/retry and scoped credentials.
- Imported records retain provenance and freshness.
- Agent handles endpoint collection and restricted local actions.
- Gateway handles infrastructure APIs and local network integrations.
- Control Plane owns authorization, policy, orchestration and audit.

## Consequences
Trivy/OpenBao/Passbolt/Wazuh/Zabbix/SaltStack/MeshCentral integrations must not leak vendor-specific data models into domain services. Provider failure should degrade only the related capability, not the whole Control Plane.
