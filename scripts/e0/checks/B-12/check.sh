#!/usr/bin/env bash
# B-12 - tenant isolation: negative tests against the built Go control plane.
#
# The check builds the real control plane from this repository, runs it against a
# throwaway PostgreSQL with the production schema (go-deployment/configs/init-db.sql)
# and executes the repository's tenant/organization/RBAC/session negative tests. A
# successful cross-tenant access is a failure here; a skipped test is never a pass.
#
# Scope note (printed at the end): provider adapters do not exist in this repository,
# so only core-level isolation is executed; provider-level negative tests are pending
# with the provider implementation.
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
set -uo pipefail

IMG="postgres:16-alpine"
SUFFIX="$$"
PG="e0-b12-pg-${SUFFIX}"
PORT=55435
ROOT="$(mktemp -d /tmp/e0-b12.XXXXXX)"

fail() { printf 'B-12: FAIL: %s\n' "$*" >&2; exit 1; }
ok() { printf 'B-12: OK: %s\n' "$*"; }
step() { printf 'B-12: -- %s\n' "$*"; }

cleanup() {
  docker rm -f "$PG" >/dev/null 2>&1 || true
  rm -rf -- "$ROOT"
}
trap cleanup EXIT INT TERM

command -v docker >/dev/null 2>&1 || fail "docker is not available in this runner"
command -v go >/dev/null 2>&1 || fail "the Go toolchain is not available in this runner"
[ -f go-deployment/configs/init-db.sql ] || fail "the production schema go-deployment/configs/init-db.sql is missing"
[ -d control-plane-go/tests/integration ] || fail "the integration test suite is missing"

PGPW="$(openssl rand -hex 16)"

step "starting PostgreSQL with the production schema"
docker pull -q "$IMG" >/dev/null 2>"$ROOT/pull.err" || fail "cannot pull ${IMG}: $(tail -n 2 "$ROOT/pull.err")"
docker run -d --name "$PG" -p "${PORT}:5432" \
  -e POSTGRES_USER=aidevops -e POSTGRES_PASSWORD="$PGPW" -e POSTGRES_DB=aidevops_test \
  "$IMG" >/dev/null 2>&1 || fail "cannot start PostgreSQL"

READY=0
for i in $(seq 1 90); do
  if docker exec "$PG" pg_isready -U aidevops -d aidevops_test -q >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 2
done
[ "$READY" = 1 ] || { docker logs --tail 30 "$PG" >&2 2>&1 || true; fail "PostgreSQL did not become ready"; }

docker cp go-deployment/configs/init-db.sql "$PG:/tmp/init-db.sql" >/dev/null 2>&1 \
  || fail "cannot place the schema into the database container"
docker exec -e PGPASSWORD="$PGPW" "$PG" psql -X -q -v ON_ERROR_STOP=1 -U aidevops -d aidevops_test \
  -f /tmp/init-db.sql >"$ROOT/schema.log" 2>&1 \
  || fail "cannot apply the production schema: $(tail -n 3 "$ROOT/schema.log")"
ok "PostgreSQL is ready and the production schema is applied"

export TEST_DATABASE_URL="postgresql://aidevops:${PGPW}@127.0.0.1:${PORT}/aidevops_test?sslmode=disable"
export GOTOOLCHAIN=auto
export CGO_ENABLED=0

TESTS=(
  TestMultiTenancy_UsersIsolation
  TestMultiTenancy_OrganizationsIsolation
  TestMultiTenancy_AgentsIsolation
  TestMultiTenancy_CrossTenantDataLeak
  TestOrganizationTenantScope
  TestRBAC_OrgAdminCanOnlySeeOwnOrganizations
  TestRBAC_GlobalAdminSeesAllOrganizations
  TestRBAC_OrgAdminCannotAccessOtherOrgs
  TestRBAC_OrgUserCannotManageUsers
  TestSessionSecurity
  TestOrganizationAPIKeySecurity
  TestFleetReportRequiresSession
)
RUN_EXPR="$(printf '%s|' "${TESTS[@]}")"
RUN_EXPR="${RUN_EXPR%|}"

step "building the control plane and running tenant-isolation negative tests"
printf 'B-12: go version: %s\n' "$(go version 2>&1)"
cd control-plane-go || fail "cannot enter the control-plane-go module"
go test ./tests/integration -count=1 -v -timeout 480s -run "$RUN_EXPR" >"$ROOT/tests.log" 2>&1
RC=$?
if [ "$RC" -ne 0 ]; then
  grep -E -- '--- (FAIL|SKIP)|panic:|FAIL\s|build failed|cannot find module' "$ROOT/tests.log" | tail -n 20
  tail -n 15 "$ROOT/tests.log"
  fail "tenant isolation tests failed (go test exit ${RC})"
fi

FAILED="$(grep -c -- '--- FAIL:' "$ROOT/tests.log")"
SKIPPED="$(grep -c -- '--- SKIP:' "$ROOT/tests.log")"
EXECUTED="$(grep -c -- '--- PASS:' "$ROOT/tests.log")"
[ "$FAILED" = 0 ] || fail "tenant isolation tests reported ${FAILED} failures"
[ "$SKIPPED" = 0 ] || fail "tenant isolation tests were skipped (${SKIPPED}); a skipped check is not a pass"
[ "$EXECUTED" -ge "${#TESTS[@]}" ] || fail "only ${EXECUTED} negative tests executed, expected at least ${#TESTS[@]}"
for name in "${TESTS[@]}"; do
  grep -q -- "--- PASS: ${name} " "$ROOT/tests.log" || fail "required negative test ${name} did not pass"
done
ok "${EXECUTED} tenant-isolation negative tests passed, 0 skipped"

NEG_FILES="$(grep -lE 'AssertHTTPStatus\(t, resp, (401|403)\)|http\.Status(Unauthorized|Forbidden)|StatusCode != 403' tests/integration/*.go 2>/dev/null | wc -l)"
[ "$NEG_FILES" -ge 4 ] || fail "the executed suite does not contain enough denied-path (401/403) assertions (${NEG_FILES} files)"
ok "${NEG_FILES} test files assert denied (401/403) responses, so the suite is negative by construction"

printf 'B-12: PASS: core tenant/organization/RBAC/session isolation verified by %d negative tests against the built control plane\n' "$EXECUTED"
printf 'B-12: RESIDUAL: provider adapters are not implemented in this repository, so provider-level isolation is pending with them\n'
