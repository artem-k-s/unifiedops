# Phase 2.5 — Engineering Foundation
Approved direction: establish reproducible AI-driven development before new features. All tasks below are pending; no test results are implied.
Existing root inventory confirms README, Makefile, .gitattributes, .clinerules, memory-bank, docs, tests, control-plane-go, infra-agent-go, go-deployment and pki. Reuse rather than duplicate.
| ID | Task | Dependency | Acceptance |
|---|---|---|---|
| UO-0251 | Read-only baseline audit | none | Record commit, modules, architecture, existing docs/tests, commands, risks and evidence |
| UO-0252 | Architecture and product docs | 0251 | Reconcile PRD, roadmap, ADR and existing memory-bank; distinguish actual from planned |
| UO-0253 | Agent instructions | 0251 | Reconcile AGENTS.md with legacy rules; no contradictory sources |
| UO-0254 | Documentation index and status | 0252 | One canonical location per fact; valid links and task state |
| UO-0255 | Test and Makefile foundation | 0251 | Existing commands preserved; module-aware check, build, integration and smoke targets verified |
| UO-0256 | CI quality gates | 0255 | PR checks run; lint, tests, build, docs and security checks fail on real errors |
| UO-0257 | Security regression tests | 0255 | Tenant isolation, RBAC, agent identity and command authorization negative tests |
| UO-0258 | Docker baseline | 0255 | Clean isolated deployment, health checks, upgrade and teardown verified |
| UO-0259 | README and release process | 0252,0258 | Verified quickstart, actual features, changelog, version and rollback instructions |
| UO-0260 | Skills and workflow | 0253,0255 | Implement, verify, security-review, update-docs and prepare-release skills validated |
| UO-0261 | Baseline acceptance | all above | CI green, owner review, unresolved risks recorded, branch protection verified |
## Next task
UO-0251 — READY. Audit only; do not change product code. Record findings in AUDIT.md and propose exact file changes. Stop for owner review.
## Product roadmap after foundation
Inventory -> monitoring -> endpoint management -> remote access -> vulnerability management -> helpdesk -> secrets -> owner dashboard -> AI operations -> production readiness. Detailed scope and ordering require reconciliation with existing PRD.
## Definition of done
Acceptance criteria met; applicable tests actually executed; security and compatibility reviewed; docs and README checked; task evidence recorded; CI green; owner acceptance. Inapplicable checks require rationale.
