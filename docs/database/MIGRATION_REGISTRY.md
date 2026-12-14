# Migration registry and concurrent ownership — 2026-12-14

Scope: coordination record, **not** a schema change, migration approval, merge approval or deployment approval. Source revision: `main` `680a9f65c6709774570b79e04aa09ad6e42bbd30`.

## Migration number allocation

| Number | State | Owner | Planned filename / purpose |
| --- | --- | --- | --- |
| 025 | MERGED | Historical | `025_service_restart_requests.sql` |
| 026 | MERGED · IMMUTABLE | UO-0257 | `026_agent_credentials.sql`; existing SPKI revocation and key expiry |
| 027 | RESERVED · CONDITIONAL | PILOT-01 / Security | Audit schema **only if** later PILOT-01 stage demonstrates need; PILOT-01.1 has **no DB changes** |
| 028 | RESERVED · CONDITIONAL | PILOT-02 / Product | Inventory schema **only if** existing schema is insufficient |
| 029 | RESERVED · BLOCKED | PR #12 / Service Restart Delivery | Rename obsolete `026_service_restart_delivery.sql` to `029_service_restart_delivery.sql` in a separately approved rebased PR |

Reserved does not mean implemented. No file named 027, 028 or 029 exists in reviewed main. Do not edit the merged 026 migration, reuse the number, or silently change its historical application semantics.

## Confirmed PR #12 conflict

[PR #12](https://github.com/artem-k-s/unifiedops/pull/12) is open, based on an outdated commit and reported non-mergeable. It adds `026_service_restart_delivery.sql`, colliding with merged `026_agent_credentials.sql`; also changes `go-deployment/configs/init-db.sql`, `tests/deployment/postgres15-smoke.sh`, API/protobuf, Control Plane and Agent paths. Its historical green CI is **not** evidence for current main.

PR #12 must be deliberately rebased or recreated on current main by its owner, with duplicate 026 eliminated, 029 considered only when sequencing is resolved, and all affected contracts/security tests rerun. No automatic merge or trust-boundary change is authorized.

## Application and release sequencing

1. Existing deployed schema 025 upgrades using the already accepted `pilot.sh migrate-026` procedure after a verified backup and with Control Plane stopped. Preserve the revoked-key list and the existing 026 migration bytes.
2. Current fresh install uses `init-db.sql`; migration files are for upgrading older schemas. Fresh and upgrade schemas must be compared before accepting *any* new numbered migration.
3. `tests/deployment/postgres15-smoke.sh` explicitly applies migration files 013–026 in numeric order. `go-deployment/ops/pilot.sh` supports only the explicit `migrate-026` maintenance path. **There is not yet a general 027–029 production migrator.**
4. If 027 or 028 is needed, implement as a separately reviewed, forward-only SQL change, with its corresponding fresh-schema change, backup/restore, PostgreSQL 15 upgrade regression, least-privilege checks, and applicable release compatibility documentation.
5. The 029 proposal is **not deployable or merge-ready** until 027/028 allocations have been resolved and the migration execution path can safely handle the resulting ordered sequence. If a reserved number remains unused, document how it is skipped or reassign numbers in a *separate owner decision before any file is merged/applied*. Do not insert speculative no-op migrations or execute 029 out of order.
6. No migration is part of authorized PILOT-01.1 Audit Foundation; only a new `internal/audit` package and focused unit/negative/race/vet tests may be implemented under that authorization.

## Single writer and path ownership

**Sole editor for shared `docs/engineering-foundation/PLAN.md` and `memory-bank/**`**: coordination function **UnifiedOps | 00 — Управление проектом**, through a dedicated documentation branch and reviewed Draft PR. PILOT-01 and PILOT-02 send brief handoffs with exact SHA, CI evidence, changes and blockers. They do **not** edit shared planning or Memory Bank files directly until ownership is explicitly transferred. A single coordination editor merges accepted facts after verifying PR state and CI, but must not assume a proposed implementation is DONE.

| Area | Responsible track | Boundary |
| --- | --- | --- |
| `control-plane-go/internal/audit/**` for PILOT-01.1 | PILOT-01 Security | No integrations, database schema, API/RBAC or deployment changes in this substage |
| Future audit API, audit writer and admin-access integration | PILOT-01 Security | New stage authorization and overlap review required |
| `infra-agent-go/internal/discovery/**` and inventory-specific tests | PILOT-02 Product | No shared auth/RBAC/audit or protobuf edits without approval |
| `go-deployment/configs/migrations/**` and `init-db.sql` | Assigned migration owner per registry | Review each schema change centrally; no concurrent edits to the same files |
| `tests/deployment/postgres15-smoke.sh`, `docs/api/control-plane-rest-api.md`, `docs/agent/configuration.md` | Coordinated single writer per proposed PR | PR #12 overlaps; inspect exact patches before ownership transfer |
| `control-plane-go/api/proto/**`, `infra-agent-go/cmd/agent/main.go`, `infra-agent-go/internal/client/grpc.go` | Explicit agreement before edit | PR #12 overlaps and contract changes need review |

## Status snapshot

- **UO-0260 DONE:** owner accepted, PR [#34](https://github.com/artem-k-s/unifiedops/pull/34) merged as `680a9f65c6709774570b79e04aa09ad6e42bbd30`, [post-merge CI 49073643900](https://github.com/artem-k-s/unifiedops/actions/runs/49073643900) 5/5 successful, [Issue #17](https://github.com/artem-k-s/unifiedops/issues/17) closed completed.
- **PILOT-01:** Security Discovery accepted and architecture approved in [owner decision](https://github.com/artem-k-s/unifiedops/issues/19#issuecomment-7703838810). **PILOT-01.1 LOCAL REVIEW (reported)**: local commit `80bdbcea4b323a7fc820a0eb08ceb971a074da09`, six new `control-plane-go/internal/audit/**` files (+590), 93% reported coverage, local unit/race/vet and independent QA APPROVE **per supplied session handoff**; SHA not found in GitHub and remote branch not published. **No exact-head GitHub CI, no owner acceptance, no merge.** Later stages not authorized.
- **PILOT-02:** **A/B CI REVIEW** — [Draft PR #36](https://github.com/artem-k-s/unifiedops/pull/36), `423492c72cd7b35a954ffc8a956a68cb9126fef2`, 20 changed files; [exact-head CI 49325842568](https://github.com/artem-k-s/unifiedops/actions/runs/49325842568) **5/5 successful** (checked). Native Windows/systemd/real Docker and architecture/security review remain; C/D stages not authorized. Docker trust-boundary design is not approved merely by this PR.
- **UO-0261:** **QA BLOCKED (reported)**, pending independent baseline acceptance: `main` branch `protected=false` verified, incomplete privileged-operation audit, ARM64 release SHA mismatch, open PILOT-01, real NAS/DR/RPO-RTO/signed-pair evidence and owner sign-off pending. Baseline reported QA tests (60 PASS, 1 SKIP, independent enrollment PASS) do not clear operational gates.
- **PR #12:** open, non-mergeable, old conflicting migration 026; must be dealt with separately.
- **Production deployment and public releases:** prohibited.

Reference: [AGENTS.md](../../AGENTS.md), [engineering PLAN](../engineering-foundation/PLAN.md), [PILOT-01 issue](https://github.com/artem-k-s/unifiedops/issues/19), [PILOT-02 issue](https://github.com/artem-k-s/unifiedops/issues/20).
