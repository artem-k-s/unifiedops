# Project Audit — supplied `ai-devops.zip`

**Audit date:** 2026-11-27  
**Scope:** static inspection of archive contents, Git metadata, selected Go code, Compose, SQL and docs.  
**Not performed:** full deployment, Go test run, dynamic security testing, pentest, secret validity check.

## 1. Repository snapshot
- Git branch `master`; HEAD `fa34d8e` (`docs: add final master plan with complete architecture and roadmap`).
- No Git remote configured in archive.
- 144 tracked files listed by Git.
- Working tree showed many modified files, but `git diff --ignore-space-at-eol --stat` was empty; likely line-ending-only differences. Confirm locally before discarding/normalizing.
- Both Go modules declare `go 1.26.0`.
- Analysis environment had Go 1.23.2; tests were not run.

## 2. What exists

### Control Plane (`control-plane-go/`)
Go HTTP server/Chi router, REST routes, HTML templates, PostgreSQL via pgx, local login/bcrypt/sessions, global roles and organization membership checks, users/organizations/API keys/agents/services/command handlers, gRPC AgentService, OpenTelemetry and TLS helpers.

### Agent (`infra-agent-go/`)
Go gRPC client, registration/heartbeat, system and service discovery, telemetry, command polling/processor and executor, YAML config, Linux systemd installer.

### Deployment (`go-deployment/`)
PostgreSQL 15, Redis 7, Control Plane, Prometheus, Grafana, Loki, OTel Collector, Jaeger and Portainer. The inspected Compose file does not define a dedicated Agent service; Agent build/install is separate.

## 3. Documentation drift
- Root README and architecture docs still use AI-DevOps naming and earlier roadmaps.
- `memory-bank/MASTER_PLAN_FINAL.md` describes UnifiedOps direction but does not prove planned modules exist.
- `activeContext.md` refers to historical HEAD `78dd139`; archive HEAD is `fa34d8e`.
- `progress.md` contains test percentages/completion claims that require revalidation.
- `memory-bank/SECURITY.md`, `SECURITY_AUDIT.md`, Compose and code disagree on security readiness.
- `docs/database/schema.md` is not necessarily the current DB schema; compare with init SQL, migrations and queries.
- Migration locations include `control-plane-go/migrations/`, `go-deployment/configs/migrations/` and `go-deployment/configs/init-db.sql`. Canonical flow is not established.

## 4. Security findings

### Critical — arbitrary command execution
`infra-agent-go/internal/executor/executor.go` runs command strings through `sh -c` / PowerShell `-Command`. `infra-agent-go/internal/commands/processor.go` passes received command text to this executor. This is arbitrary remote command execution. Do not extend or expose it to AI. Replace with typed allowlisted operations or disable until replacement.

### Critical — default agent key
`infra-agent-go/internal/commands/processor.go` falls back to a hardcoded default API key if `AGENT_API_KEY` is missing. Remove fallback and fail closed.

### High — gRPC identity and tenant binding
`control-plane-go/internal/api/grpc/server.go` assigns a fixed default tenant during registration and looks up existing agents by hostname only. The inspected AgentService methods do not show application-level authz interceptors. mTLS is useful transport protection but must map the certificate to an agent identity, tenant and allowed operations.

### High — transport/session defaults
- `control-plane-go/cmd/server/main.go` defaults TLS and mTLS flags to false.
- `control-plane-go/internal/auth/auth.go` sets session cookie `Secure: false`.
- CORS in `cmd/server/main.go` allows `*`.
- Agent command polling uses `http.DefaultClient` without a dedicated timeout/TLS policy in the inspected processor.

### High — deployment configuration
Compose includes inline DB credentials/placeholders, mutable `latest` tags, published service ports and Portainer with Docker socket. Require explicit secrets, pin versions/digests, restrict bind addresses/firewall, and treat Docker socket access as host-root-equivalent.

### Archive hygiene
The ZIP includes `.env`, private PEM key files under `pki/` and test certificate paths, and executable binaries. These local files were not in the inspected Git tracked-file list, but were included in the ZIP. `.gitignore` does not prevent custom ZIP/export tools from packaging ignored files. If any key/credential was used in a real environment, rotate/revoke it. Do not redistribute this archive as-is.

## 5. Recommended sequence
1. Determine whether archived `.env` and PEM keys were test-only or used.
2. Rotate/revoke real credentials and certificates.
3. Clean archive/export process.
4. Disable/replace arbitrary command execution and remove default key fallback.
5. Secure gRPC enrollment, identity binding and authorization.
6. Enforce production TLS, cookie, CORS, CSRF, rate limits and request limits.
7. Audit privileged REST routes for tenant/org scope.
8. Select one migration tool/path.
9. Run tests in Go 1.26+ environment.
10. Then implement UnifiedOps domain foundation and inventory/security modules.

## 6. Confidence
High confidence for findings directly visible in inspected source. No claim is made about runtime environment, real key usage, deployment exposure or uninspected code paths.
