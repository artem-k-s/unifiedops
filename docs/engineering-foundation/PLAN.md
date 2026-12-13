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
| UO-0260 | [Codex workflow](CODEX.md) | 0253,0255,0256 | REVIEW · eight skills, negative fixtures, CI link checks and independent handoff |
| UO-0261 | Baseline acceptance | all above | CI green, owner review, unresolved risks recorded, branch protection verified. ARM64 blocked until native Pi 5 smoke passes for exact release SHA |
## Acceptance history
UO-0255 was accepted and merged in [PR #4](https://github.com/artem-k-s/unifiedops/pull/4). The [Pi 5 run](https://github.com/artem-k-s/unifiedops/actions/runs/48733724604) used PostgreSQL 17.12. GitHub-hosted CI exercised the PostgreSQL 15 Compose test profile. [Test plan](../development/TEST_PLAN.md)

UO-0256 merged in [PR #5](https://github.com/artem-k-s/unifiedops/pull/5). UO-0258 merged in [PR #32](https://github.com/artem-k-s/unifiedops/pull/32) after owner acceptance. [Post-merge CI](https://github.com/artem-k-s/unifiedops/actions/runs/48949397520) passed.

The UO-0257 P0 tenant isolation package was merged in [PR #3](https://github.com/artem-k-s/unifiedops/pull/3). The package scopes organization changes, membership, and associated Settings user flows to the session tenant. [Audit](AUDIT.md) · [Security status](../../memory-bank/SECURITY.md#uo-0257-tenant-isolation)

UO-0251 audit findings remain in [AUDIT.md](AUDIT.md). [UO-0257](UO-0257.md) was accepted and merged in [PR #31](https://github.com/artem-k-s/unifiedops/pull/31) with migration 026. [UO-0258](https://github.com/artem-k-s/unifiedops/issues/15) is complete. Operational checks remain in [UO-0261](https://github.com/artem-k-s/unifiedops/issues/18) and [PILOT-11](https://github.com/artem-k-s/unifiedops/issues/29).
## Product roadmap after foundation
Inventory -> monitoring -> endpoint management -> remote access -> vulnerability management -> helpdesk -> secrets -> owner dashboard -> AI operations -> production readiness. Detailed scope and ordering require reconciliation with existing PRD.
## Definition of done
Acceptance criteria met; applicable tests actually executed; security and compatibility reviewed; docs and README checked; task evidence recorded; CI green; owner acceptance. Inapplicable checks require rationale.

UO-0259 accepted and merged in [#33](https://github.com/artem-k-s/unifiedops/pull/33) at c010ecc. [Post-merge CI](https://github.com/artem-k-s/unifiedops/actions/runs/49071597105) passed. ARM64 acceptance remains in #18.
