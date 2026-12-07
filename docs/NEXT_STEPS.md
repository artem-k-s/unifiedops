# Next Steps — First Engineering Sprint

[Текущий этап и карта возможностей](FEATURES.md) — состояние продукта на 7 декабря 2026 года.

## Sprint 0A — Secure repository and archive
- [ ] Determine whether archived `.env` and PEM keys were test-only or used.
- [ ] Rotate/revoke real credentials and certificates if applicable.
- [ ] Add archive allowlist; exclude `.env`, private keys, binaries, local DB data and `.git` unless explicitly requested.
- [ ] Confirm `.gitignore` and secret scanning.
- [x] Require a PostgreSQL password in the base stack and a separate Grafana password in the [optional monitoring stack](../go-deployment/README.md#1-build-and-start).
- [ ] Pin infrastructure image versions/digests and restrict published ports.
- [x] Remove Portainer and its Docker socket mount from the deployment templates.
- [ ] Review existing deployments for previously installed Portainer instances.

## Sprint 0B — Close remote execution blockers
- [x] Disable legacy arbitrary shell execution in the agent and retire the legacy REST write routes.
- [x] Remove the default `AGENT_API_KEY` fallback and use organization-issued keys.
- [ ] Replace command strings with typed action contracts.
- [ ] Add policy, target scope, TTL, idempotency, approval and audit.
- [x] Verify that the agent rejects arbitrary shell execution and the legacy REST write routes return `410 Gone`.
- [ ] Cover the future typed operations with negative policy and authorization tests.

## Sprint 0C — Secure agent identity
- [ ] Define enrollment token lifecycle.
- [x] Bind the agent public key to the agent ID, tenant and organization.
- [ ] Add gRPC authentication/authorization interceptors.
- [ ] Verify certificate revocation/rotation.
- [x] Match enrollment by certificate identity and organization.
- [x] Verify tenant and organization isolation for registration, heartbeat and inventory.

## Sprint 0D — Application security
- [x] Require TLS and agent mTLS in the production profile.
- [x] Protect sessions with Secure cookies over HTTPS and enforce same-origin writes.
- [x] Configure an explicit CORS origin list.
- [ ] API rate limits and request size limits.
- [ ] Audit privileged actions.
- [ ] Test routes for auth and tenant/org scope.

## Sprint 0E — Build reproducibility
- [ ] Set up Go 1.26+ in dev/CI.
- [x] Run both Go test suites with isolated PostgreSQL and HTTPS HTTP tests.
- [x] Run `go vet ./...` for both modules.
- [ ] Add linting and dependency/image scanning.
- [x] Document [local setup](../QUICKSTART.md), [testing](development/TEST_PLAN.md), migrations and [backup/restore](database/backup-restore.md).
- [x] Use `psql` for [deployment SQL migrations](../go-deployment/README.md#схема-postgresql-и-порядок-обновления).

## Inventory and Trivy

- [x] Asset catalog, observation freshness, Docker, local interfaces, VMware and SNMPv3 inventory.
- [x] Trivy Docker image reports, CycloneDX SBOM, verified OS package findings, reported fixes and temporary image finding exceptions.
- [x] Exercise catalog and Trivy reads on a [synthetic fleet of 1000 agents](development/FLEET_PERFORMANCE.md).
- [ ] Verify VMware and SNMPv3 settings against customer equipment.
- [ ] Add infrastructure-as-code report support.
- [x] Verify a fresh Compose deployment, first sign-in, agent inventory, optional monitoring and database restore.
- [ ] Review the release in the target deployment environment and apply the database upgrade.

## Exit gate
Automated remediation and AI-triggered operations depend on a verified typed operations model and completion of the agent identity checks.
