# ADR-0015: Shared Infrastructure Services

- Status: Proposed; compatibility to be confirmed in E0
- Date: 2026-12-25

## Context

Each open-source product typically ships with its own database, cache and object storage. Installing a separate
instance per product multiplies resource usage, backup jobs, upgrade paths and failure domains — unacceptable for
small on-premise installations.

## Decision

- Shared Infrastructure Services (SIS) is the default: one PostgreSQL instance, one MariaDB instance, one
  Valkey/Redis, one Keycloak/OIDC, one secrets store, one S3-compatible object store, one reverse proxy, one PKI,
  one telemetry stack, one AI gateway, one centralised backup control.
- Products keep their own architecture and data; they are never asked to share schemas or tables.
- Isolation requirements:
  - **PostgreSQL**: separate logical databases, separate owner and application roles, explicit `REVOKE CONNECT` on
    other databases, separate default privileges. `search_path` is hygiene, **not** an isolation boundary.
  - **Valkey/Redis**: logical DBs and key prefixes are **not** a security boundary; require a dedicated instance or an
    ACL user restricted by key/command prefix with network policy.
- Placement variants: **Shared**, **Dedicated**, **Connected**. Switching between them must not require business-logic
  changes, only configuration and reconciliation.
- SIS compatibility is a **product selection criterion**: other things being equal, prefer products that can use the
  infrastructure already operated.
- Compatibility of each product with shared services is marked `PROPOSED (E0)` until verified.

## Consequences

- Fewer services, backups and upgrade paths; smaller footprint on small servers and ARM64.
- One shared component becomes a shared failure domain: mitigation is documented degradation behaviour, independent
  backups per logical database, and the ability to extract a component to a dedicated instance.
- Products that cannot share (GLPI needs MariaDB, MeshCentral needs its own store, Wazuh runs its own indexer) are
  documented as exceptions, not forced.
