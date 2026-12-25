# ADR-0009: Provider Replaceability and Functional Contracts

- Status: Proposed; implementation pending; requires E0 confirmation for provider APIs
- Date: 2026-12-25

## Context

UnifiedOps is an integration and operations control plane over existing open-source products. Any hard dependency on
a single vendor would make the product non-portable for MSPs and risky for on-premise deployments.

## Decision

- Every functional area is covered by a provider behind a minimal functional contract (Go interface) owned by
  UnifiedOps, not by the product's full API.
- Each provider declares capabilities and limits; unsupported operations return an explicit error, and the UI hides
  them instead of silently degrading.
- Providers are registered statically in code; no dynamic plugin loading and no universal provider SDK.
- Internal identifiers are primary. External identifiers live only in `provider_ref`, together with confidence,
  provenance and freshness.
- Several instances of the same product and several providers for the same area are supported, with routing by scope
  (company, tags, criticality) and priority.
- **Provider replacement** (a different product) and **instance change** (another instance of the same product) are
  separate acceptance checks, verified by two distinct drills in E0.
- Each provider has a contract test suite executed against a pinned version; a version change requires a separate PR
  including a capability probe and a licence check.

## Consequences

- Vendor-specific data models must not leak into domain services (consistent with ADR-0003).
- Provider failure degrades only its own capability.
- A workflow engine is not part of this decision; it is introduced only when durable multi-step execution is proven
  necessary.
