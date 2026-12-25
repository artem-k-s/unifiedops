# ADR-0010: Canonical Asset Registry and Reconciliation

- Status: Proposed; implementation pending; schema details subject to E0
- Date: 2026-12-25

## Context

Assets are described by several products at once (MeshCentral, Zabbix, Wazuh, GLPI, osquery). Copying product
databases into UnifiedOps would create a second, permanently stale CMDB and violate data ownership.

## Decision

- UnifiedOps owns a **thin canonical registry**: identity, company, kind, canonical name, criticality, lifecycle,
  first/last seen, plus relationships and ownership.
- External objects are linked through `provider_ref` (internal id, provider instance, object type, external id,
  confidence, provenance, freshness). External ids are never primary keys.
- Product facts are read on demand through provider APIs and cached with an explicit TTL and freshness marker.
- Reconciliation rules are deterministic: hostname/FQDN → MAC/serial → native agent id, with confidence scoring and a
  manual conflict queue. No silent merges.
- Missing observations lead to `retired_at`, never to silent deletion; history of links is preserved.
- A CMDB product (GLPI/iTop/NetBox) may hold deep CMDB data; UnifiedOps keeps only links to it.

## Consequences

- Replacing a provider requires reconciliation, not data migration of product data.
- "No data" is a first-class state and must never be rendered as healthy.
- Extended inventory (packages, services, containers) is provided by osquery/Zabbix/Wazuh rather than by the existing
  UnifiedOps agent collectors, which are frozen until equivalence is confirmed.
