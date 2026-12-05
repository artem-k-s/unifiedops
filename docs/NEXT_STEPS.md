# Next Steps — First Engineering Sprint

## Sprint 0A — Secure repository and archive
- [ ] Determine whether archived `.env` and PEM keys were test-only or used.
- [ ] Rotate/revoke real credentials and certificates if applicable.
- [ ] Add archive allowlist; exclude `.env`, private keys, binaries, local DB data and `.git` unless explicitly requested.
- [ ] Confirm `.gitignore` and secret scanning.
- [x] Require PostgreSQL and Grafana passwords in the [Compose environment](../go-deployment/README.md#1-build-and-start).
- [ ] Pin infrastructure image versions/digests and restrict published ports.
- [ ] Review Portainer/Docker socket exposure.

## Sprint 0B — Close remote execution blockers
- [ ] Disable legacy arbitrary shell execution or put it behind a temporary explicit kill switch.
- [ ] Remove default `AGENT_API_KEY` fallback.
- [ ] Replace command strings with typed action contracts.
- [ ] Add policy, target scope, TTL, idempotency, approval and audit.
- [ ] Add negative security tests.

## Sprint 0C — Secure agent identity
- [ ] Define enrollment token lifecycle.
- [ ] Bind certificate/public key to agent ID + tenant + organization.
- [ ] Add gRPC authentication/authorization interceptors.
- [ ] Verify certificate revocation/rotation.
- [ ] Prevent hostname-only identity matching.
- [ ] Verify tenant/org isolation for register, heartbeat and inventory.

## Sprint 0D — Application security
- [ ] TLS required in production profile.
- [ ] Secure session cookie and CSRF protection.
- [ ] Explicit CORS origins.
- [ ] API rate limits and request size limits.
- [ ] Audit privileged actions.
- [ ] Test routes for auth and tenant/org scope.

## Sprint 0E — Build reproducibility
- [ ] Set up Go 1.26+ in dev/CI.
- [ ] Run `go test ./...` in both modules.
- [ ] Run `go vet ./...`.
- [ ] Add linting and dependency/image scanning.
- [ ] Document local setup, test DB, migrations and backup/restore.
- [x] Use `psql` for [deployment SQL migrations](../go-deployment/README.md#схема-postgresql-и-порядок-обновления).

## Exit gate
Do not add automated remediation or AI-triggered operations until command execution and agent identity blockers are closed.
