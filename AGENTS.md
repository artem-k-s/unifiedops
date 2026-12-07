# UnifiedOps — engineering instructions
Product: on-prem-first IT security and operations for SMB, open-source components. Preserve existing Go Control Plane and Agent architecture.
Read docs/engineering-foundation/PLAN.md first for foundation work; otherwise read only the approved task and relevant existing documentation. Existing memory-bank and .clinerules are legacy context to reconcile, not automatically verified facts.
One approved task per session. Inspect git status; preserve user changes. Define acceptance criteria, inspect targeted code, implement minimal changes, add regression tests, run relevant checks, review diff, update affected docs and task status. Do not start another task without approval.
Never claim unrun tests passed. Record commands, outcomes, skipped checks and blockers. READY -> IN_PROGRESS -> REVIEW -> DONE only after required CI and owner acceptance; BLOCKED when necessary.
Enforce tenant isolation, server-side RBAC, secure agent identity, audit privileged actions, no secrets in logs or Git. Test negative authorization paths.
Update README for public behavior or setup, API contracts for API changes, migration and upgrade docs for schema changes, ADR for architecture decisions, changelog for user-visible changes. Avoid duplicate documentation.
Require approval for breaking contracts, destructive migrations, new major dependencies, trust-boundary changes, production deployment and merge. Use isolated test environments.
Economy: targeted searches, concise outputs, reuse existing scripts, no whole-repo scans except approved audit, no unrelated refactoring. Stop after two unsuccessful attempts at the same fix and report evidence.
