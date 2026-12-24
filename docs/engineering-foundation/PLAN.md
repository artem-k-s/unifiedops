# Phase 2.5 — Engineering Foundation
Approved direction: establish reproducible AI-driven development before new features. See the status notes below for work in progress or review.
Existing root inventory confirms README, Makefile, .gitattributes, .clinerules, memory-bank, docs, tests, control-plane-go, infra-agent-go, go-deployment and pki. Reuse rather than duplicate.
| ID | Task | Dependency | Acceptance |
|---|---|---|---|
| UO-0251 | Read-only baseline audit | none | Record commit, modules, architecture, existing docs/tests, commands, risks and evidence |
| UO-0252 | Architecture and product docs | 0251 | Reconcile PRD, roadmap, ADR and existing memory-bank; distinguish actual from planned |
| UO-0253 | Agent instructions | 0251 | Reconcile AGENTS.md with legacy rules; no contradictory sources |
| UO-0254 | Documentation index and status | 0252 | One canonical location per fact; valid links and task state |
| UO-0255 | Test and Makefile foundation | 0251 | Existing commands preserved; module-aware check, build, integration and smoke targets verified |
| UO-0256 | CI quality gates | 0255 | PR checks run; lint, tests, build, docs and security checks fail on real errors |
| UO-0257 | Security regression tests | P0 tenant isolation before 0255, remaining coverage after 0255 | Tenant isolation, RBAC, agent identity and command authorization negative tests |
| UO-0258 | [Production deployment](../../go-deployment/PILOT.md) | 0256 | DONE · PostgreSQL 15, least privilege, encrypted off-host backup, restore and rollback on 026 |
| UO-0259 | [Signed releases](../releases/README.md) | 0258 | DONE · SemVer, six binaries, verified staging, SBOM and rollback. Offline Ed25519, reserved → installed or failed, installed-only rollback, local evidence archive |
| UO-0260 | [Codex workflow](CODEX.md) | 0253,0255,0256 | **DONE** · owner accepted, [PR #34](https://github.com/artem-k-s/unifiedops/pull/34) merged as 680a9f6; [post-merge CI](https://github.com/artem-k-s/unifiedops/actions/runs/49073643900) 5/5; [Issue #17](https://github.com/artem-k-s/unifiedops/issues/17) closed |
| UO-0261 | Baseline acceptance | all above | CI green, owner review, unresolved risks recorded, branch protection verified. ARM64 blocked until native Pi 5 smoke passes for exact release SHA |
## Acceptance history
UO-0255 was accepted and merged in [PR #4](https://github.com/artem-k-s/unifiedops/pull/4). The [Pi 5 run](https://github.com/artem-k-s/unifiedops/actions/runs/48733724604) used PostgreSQL 17.12. GitHub-hosted CI exercised the PostgreSQL 15 Compose test profile. [Test plan](../development/TEST_PLAN.md)

UO-0256 merged in [PR #5](https://github.com/artem-k-s/unifiedops/pull/5). UO-0258 merged in [PR #32](https://github.com/artem-k-s/unifiedops/pull/32) after owner acceptance. [Post-merge CI](https://github.com/artem-k-s/unifiedops/actions/runs/48949397520) passed.

The UO-0257 P0 tenant isolation package was merged in [PR #3](https://github.com/artem-k-s/unifiedops/pull/3). The package scopes organization changes, membership, and associated Settings user flows to the session tenant. [Audit](AUDIT.md) · [Security status](../../memory-bank/SECURITY.md#uo-0257-tenant-isolation)

UO-0251 audit findings remain in [AUDIT.md](AUDIT.md). [UO-0257](UO-0257.md) was accepted and merged in [PR #31](https://github.com/artem-k-s/unifiedops/pull/31) with migration 026. [UO-0258](https://github.com/artem-k-s/unifiedops/issues/15) is complete. Operational checks remain in [UO-0261](https://github.com/artem-k-s/unifiedops/issues/18) and [PILOT-11](https://github.com/artem-k-s/unifiedops/issues/29).
## Active product work and coordination (2026-12-15)
- **PILOT-01 · [Issue #19](https://github.com/artem-k-s/unifiedops/issues/19):** Security Discovery ACCEPTED; [architecture and owner decisions](https://github.com/artem-k-s/unifiedops/issues/19#issuecomment-7703838810) APPROVED. **PILOT-01.1 DONE**: owner accepted [PR #37](https://github.com/artem-k-s/unifiedops/pull/37), HEAD `80bdbce`, merged into `81052342c6f5a949569e5491d5e2b698e192c4b5`; [post-merge CI 49602668425](https://github.com/artem-k-s/unifiedops/actions/runs/49602668425) 5/5. QA-01 Medium persistence mapping/round-trip, QA-02 Low negative reason_code, QA-03 Low JSON contract remain open. **PILOT-01.2 DONE**: migration 027 (audit persistence schema) merged via [PR #64](https://github.com/artem-k-s/unifiedops/pull/64); [ADR-0008](../../memory-bank/decisions/ADR-0008-audit-persistence.md). Schema precedes the writer/read API — that remains a later substage.
- **PILOT-02 · [Issue #20](https://github.com/artem-k-s/unifiedops/issues/20):** **A/B-R1 REVIEW**: [Draft PR #36](https://github.com/artem-k-s/unifiedops/pull/36), HEAD `30125a22e7816f8b7f6b8dc5a68202d6d76aeb78`, [CI 49331059090](https://github.com/artem-k-s/unifiedops/actions/runs/49331059090) success. Independent acceptance of corrections and native evidence pending; C/D, merge and automatic rebase not authorized.
- **Migration/ownership registry:** [026–029, sequencing, PR #12 conflict and sole shared-doc editor](../database/MIGRATION_REGISTRY.md). **Shared PLAN and Memory Bank writer: UnifiedOps | 00 — Управление проектом**, via reviewed documentation PR. Product sessions provide evidence and do not edit shared files.
- **UO-0261 · [Issue #18](https://github.com/artem-k-s/unifiedops/issues/18):** **QA BLOCKED**: `main` protected=false, privileged admin audit incomplete, native ARM64 SHA gate, PILOT-01 incomplete, NAS/DR/RPO-RTO and signed-build pairing not accepted, owner sign-off pending. Release/deployment gates remain in force.

## Product roadmap after foundation
Inventory -> monitoring -> endpoint management -> remote access -> vulnerability management -> helpdesk -> secrets -> owner dashboard -> AI operations -> production readiness. Detailed scope and ordering require reconciliation with existing PRD.
## Definition of done
Acceptance criteria met; applicable tests actually executed; security and compatibility reviewed; docs and README checked; task evidence recorded; CI green; owner acceptance. Inapplicable checks require rationale.

UO-0259 accepted and merged in [#33](https://github.com/artem-k-s/unifiedops/pull/33) at c010ecc. [Post-merge CI](https://github.com/artem-k-s/unifiedops/actions/runs/49071597105) passed. ARM64 acceptance remains in #18.
