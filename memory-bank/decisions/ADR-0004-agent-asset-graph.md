# ADR-0004. Agent inventory asset graph

- Status: Accepted
- Date: 2026-12-05

## Context

An authenticated agent submits bounded inventory snapshots. The inventory API exposes the original payload, while product features need stable IDs, typed relationships, provenance and timestamps. Native package identities can coexist across versions and architectures.

## Decision

- PostgreSQL maintains an asset graph from each accepted agent snapshot in the same transaction. The original snapshot remains available for diagnostics and compatibility.
- Assets carry a provider, its native identity, tenant and organization ownership, observed and received times, and the reported attributes.
- Within the agent provider, stable identity includes agent, tenant, organization and asset kind. The native identity is the agent ID for a host, service type and name for a service, and package source, name, architecture and version for an installation.
- Foreign keys keep both ends of a relationship inside the same agent, tenant and organization. The first relationship types are `hosts_service` and `has_installed_package`.
- A successful collection reconciles the complete section. An omitted section retains the last observation timestamps. Missing assets from a complete section are retired. Rediscovery within the same identity restores the existing UUID.
- The API serves the current agent scope. The first accepted report in a new scope retires observations from the previous scope. Graph readers see active assets and relationships between active assets.
- Migration `013` backfills the graph from current scoped snapshots and preserves identities on repeated application.
- Migration `018` projects local interfaces from the agent report. The native identity is the interface name. The host owns the interface through `has_network_interface`. Changes to addresses and MTU update that interface, while a rename creates an asset under the new name.

## Consequences

The graph has stable references for inventory consumers. A package upgrade can retire one installation and create another while allowing several installed versions to coexist. The first release scopes graph ownership to an agent. Additional providers require explicit identity and relationship rules.
