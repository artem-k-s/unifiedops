# Migration registry and concurrent ownership — 2026-12-14

Scope: coordination record, **not** a schema change, migration approval, merge approval or deployment approval. Reviewed main: `81052342c6f5a949569e5491d5e2b698e192c4b5` (2026-12-15).

## Migration number allocation

| Number | State | Owner | Planned filename / purpose |
| --- | --- | --- | --- |
| 025 | MERGED | Historical | `025_service_restart_requests.sql` |
| 026 | MERGED · IMMUTABLE | UO-0257 | `026_agent_credentials.sql`; existing SPKI revocation and key expiry |
| 027 | MERGED · IMMUTABLE | PILOT-01 / Security | `027_audit_persistence.sql`; audit v1 (`audit_events`, `audit_outbox`), forward-only after 026 |
| 028 | RESERVED · CONDITIONAL | PILOT-02 / Product | Inventory schema **only if** existing schema is insufficient |
| 029 | PROPOSED · IMMUTABLE | PR #12 / Service Restart Delivery | Renamed `026_service_restart_delivery.sql` → `029_service_restart_delivery.sql`; carried in the pilot kit under option A with the blob hash `96121fa005b75765c0564aaa8ae85721379689427c59edefef87e53a59837dd3` (462 bytes, LF). Published artifacts are untouched. Signing the kit remains a separate owner-run release step |
| 030 | RESERVED · AUDIT | PILOT-01.3 / Security | Audit v1 writer and read API: action CHECK extension, `actor_type='service'`, immutability trigger plus retention function, read role. No file exists |
| 031 | RESERVED · MONITORING | PILOT-03 / Product | Host metrics samples and alert state: raw 7 days, hourly rollups 90 days, rules and alert lifecycle. No file exists |

`027_audit_persistence.sql` is merged into main (see Status snapshot) and is forward-only with pinned bytes; do not edit it after application. `028` stays unused and is skipped, not faked with a no-op file. `029` exists only on its review branch. `030` is reserved for the audit writer (PILOT-01.3) and `031` for monitoring (PILOT-03); neither file may be created before the owner approves the stage. Do not edit the merged `026`/`027` bytes, reuse a number, or silently change historical application semantics.

## Confirmed PR #12 conflict

[PR #12](https://github.com/artem-k-s/unifiedops/pull/12) is open, based on an outdated commit and reported non-mergeable. It adds `026_service_restart_delivery.sql` (renamed to `029_service_restart_delivery.sql`), colliding with merged `026_agent_credentials.sql`; also changes `go-deployment/configs/init-db.sql`, `tests/deployment/postgres15-smoke.sh`, API/protobuf, Control Plane and Agent paths. Its historical green CI is **not** evidence for current main.

**2026-12-24 Rebase in progress:** Branch `work/pr12-rebase-029` created from main `cb1f91a`. Migration file renamed 026→029. All four merge conflicts resolved (README.md, init-db.sql, postgres15-smoke.sh, enrollment_test.go). Draft PR pending CI verification.

PR #12 must be deliberately rebased or recreated on current main by its owner, with duplicate 026 eliminated, 029 considered only when sequencing is resolved, and all affected contracts/security tests rerun. No automatic merge or trust-boundary change is authorized.

## Application and release sequencing

1. Existing deployed schema 025 upgrades using the already accepted `pilot.sh migrate-026` procedure after a verified backup and with Control Plane stopped. Preserve the revoked-key list and the existing 026 migration bytes.
2. Current fresh install uses `init-db.sql`; migration files are for upgrading older schemas. Fresh and upgrade schemas must be compared before accepting *any* new numbered migration.
3. `tests/deployment/postgres15-smoke.sh` applies `013–026` in numeric order, then `027` explicitly so that its replay rejection can be asserted, then `029`. Number `028` stays unused and is skipped, not faked with a no-op file. The fresh `init-db.sql` schema and the upgraded schema are still compared column by column, which is what proves the new `029` columns agree on both paths. `go-deployment/ops/pilot.sh` supports the explicit `migrate-026`, `migrate-027` and `migrate-029` maintenance paths; each one checks its own precondition, takes a verified backup and refuses replay. `go-deployment/ops/pilot-archive.sh` ships `init-db.sql`, `026`, `027`, `029` and the least-privilege `ops/pilot-role.sql`, and pins **each of those five** SQL files by the SHA-256 of its committed blob (LF content, never the working-tree bytes), so an edited or missing file aborts packaging before any bytes are written. The script also refuses a dirty work tree and, when given an expected commit, refuses to package a different `HEAD`; the packed commit SHA is printed on stderr. It does **not** sign the kit: signing stays the manual owner step described in `go-deployment/PILOT.md`.
4. If 027 or 028 is needed, implement as a separately reviewed, forward-only SQL change, with its corresponding fresh-schema change, backup/restore, PostgreSQL 15 upgrade regression, least-privilege checks, and applicable release compatibility documentation.
5. `029` ships in this PR under option A: additive (`ADD COLUMN IF NOT EXISTS` plus one partial index), applied strictly after `027`, packaged in the kit with a pinned blob hash, and no accepted migration byte is edited. There is still **no general `028+` migrator**: `028` is skipped, and any future number needs its own approved `migrate-*` path. Rollback for `029` is application rollback, not DDL: the columns stay and are harmless, and a schema-level rollback means restoring the backup that `migrate-029` takes before applying.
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
- **PILOT-01:** Security Discovery accepted and architecture approved in [owner decision](https://github.com/artem-k-s/unifiedops/issues/19#issuecomment-7703838810). **PILOT-01.1 DONE**: owner accepted [PR #37](https://github.com/artem-k-s/unifiedops/pull/37), HEAD `80bdbce`, merged into `81052342c6f5a949569e5491d5e2b698e192c4b5`; [post-merge CI 49602668425](https://github.com/artem-k-s/unifiedops/actions/runs/49602668425) 5/5. QA-01 Medium persistence mapping/round-trip, QA-02 Low negative reason_code, QA-03 Low JSON contract remain open. **PILOT-01.2 DONE**: owner approved migration 027; merged via [PR #64](https://github.com/artem-k-s/unifiedops/pull/64) into main `8d98425` (schema `5abc471`), [CI 51617318033](https://github.com/artem-k-s/unifiedops/actions/runs/51617318033) green. Writer and audit read API are out of scope for 027.
- **PILOT-02:** **A/B-R1 REVIEW**: [Draft PR #36](https://github.com/artem-k-s/unifiedops/pull/36), HEAD `30125a22e7816f8b7f6b8dc5a68202d6d76aeb78`, [CI 49331059090](https://github.com/artem-k-s/unifiedops/actions/runs/49331059090) success. Independent acceptance of corrections and native evidence pending; C/D, merge and automatic rebase not authorized.
- **UO-0261:** **QA BLOCKED (reported)**, pending independent baseline acceptance: `main` branch `protected=false` verified, incomplete privileged-operation audit, ARM64 release SHA mismatch, open PILOT-01, real NAS/DR/RPO-RTO/signed-pair evidence and owner sign-off pending. Baseline reported QA tests (60 PASS, 1 SKIP, independent enrollment PASS) do not clear operational gates.
- **PR #12:** open, non-mergeable, old conflicting migration 026; must be dealt with separately.
- **Production deployment and public releases:** prohibited.

Reference: [AGENTS.md](../../AGENTS.md), [engineering PLAN](../engineering-foundation/PLAN.md), [PILOT-01 issue](https://github.com/artem-k-s/unifiedops/issues/19), [PILOT-02 issue](https://github.com/artem-k-s/unifiedops/issues/20).
