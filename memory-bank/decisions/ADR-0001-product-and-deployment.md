# ADR-0001: Product Scope and Deployment Baseline

- Status: Accepted
- Date: 2026-11-27

## Context
The product evolves from AI-DevOps infrastructure management MVP into a unified IT operations and security platform.

## Decisions
1. Product name: UnifiedOps.
2. Primary deployment: on-premise.
3. Scope: inventory, monitoring, security, updates, secrets/access, service desk, remote operations, automation and AI assistance.
4. User groups: administrators, employees, IT managers and business owners.
5. External open-source systems are integrated behind UnifiedOps UX and provider adapters where practical.
6. Existing Go Control Plane and Go Agent are the implementation baseline; no rewrite without evidence and ADR.
7. Initial architecture: modular monolith with explicit module boundaries.

## Consequences
- Canonical UnifiedOps domain model is required.
- Provider capability/health/config contracts are required.
- Role-specific views are required.
- Security and recovery capabilities precede broad remote execution.
- On-premise install, upgrade, backup and restore are first-class workflows.
