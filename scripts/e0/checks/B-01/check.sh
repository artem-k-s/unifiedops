#!/usr/bin/env bash
# B-01 - River on PostgreSQL: idempotent enqueue, retries, cancellation, recovery
# after kill -9, organization isolation and concurrency limits.
#
# This is CI code, not product code: the check builds the standalone Go harness in
# ./harness (riverqueue/river + pgx), starts a throwaway PostgreSQL container and
# executes every scenario against it. A worker process that is killed with SIGKILL
# is the only way to prove crash recovery instead of simulating it.
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
set -uo pipefail

IMG="postgres:16-alpine"
SUFFIX="$$"
PG="e0-b01-pg-${SUFFIX}"
PORT=55441
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(mktemp -d /tmp/e0-b01.XXXXXX)"

fail() { printf 'B-01: FAIL: %s\n' "$*" >&2; exit 1; }
ok() { printf 'B-01: OK: %s\n' "$*"; }
step() { printf 'B-01: -- %s\n' "$*"; }

cleanup() {
  docker rm -f "$PG" >/dev/null 2>&1 || true
  rm -rf -- "$ROOT"
}
trap cleanup EXIT INT TERM

command -v docker >/dev/null 2>&1 || fail "docker is not available in this runner"
if ! command -v go >/dev/null 2>&1; then
  echo "B-01: REQUIRED_PENDING: the Go toolchain is not available in this runner, so the River harness cannot be built."
  exit 2
fi
[ -f "${HERE}/harness/go.mod" ] || fail "the River harness module is missing"

PGPW="$(openssl rand -hex 16)"

step "starting PostgreSQL 16 (${IMG})"
docker pull -q "$IMG" >/dev/null 2>"$ROOT/pull.err" || fail "cannot pull ${IMG}: $(tail -n 2 "$ROOT/pull.err")"
docker run -d --name "$PG" -p "${PORT}:5432" \
  -e POSTGRES_USER=e0 -e POSTGRES_PASSWORD="$PGPW" -e POSTGRES_DB=e0 \
  "$IMG" >/dev/null 2>&1 || fail "cannot start PostgreSQL"

READY=0
for i in $(seq 1 90); do
  if docker exec "$PG" pg_isready -U e0 -d e0 -q >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 2
done
[ "$READY" = 1 ] || { docker logs --tail 30 "$PG" >&2 2>&1 || true; fail "PostgreSQL did not become ready"; }
ok "PostgreSQL is ready on 127.0.0.1:${PORT}"

export DATABASE_URL="postgresql://e0:${PGPW}@127.0.0.1:${PORT}/e0?sslmode=disable"
export GOTOOLCHAIN=auto
export CGO_ENABLED=0
export GOFLAGS=-mod=mod

step "building the River harness (riverqueue/river + pgx)"
printf 'B-01: go version: %s\n' "$(go version 2>&1)"
( cd "${HERE}/harness" && go build -o "${ROOT}/b01" . ) >"$ROOT/build.log" 2>&1 \
  || { tail -n 25 "$ROOT/build.log"; fail "cannot build the River harness"; }
ok "harness built"

step "running scenarios against PostgreSQL"
"$ROOT/b01" 2>&1 | tee "$ROOT/run.log"
RC=${PIPESTATUS[0]}
if [ "$RC" -eq 2 ]; then
  fail "the harness could not connect to PostgreSQL (see output above)"
fi
if [ "$RC" -ne 0 ]; then
  fail "the River harness reported failed scenarios (exit ${RC}); see B-01: FAIL lines above"
fi
grep -q '^B-01: PASS:' "$ROOT/run.log" || fail "the harness did not report PASS"
ok "all River scenarios passed (idempotency, retries, cancellation, crash recovery, isolation, limits)"
printf 'B-01: PASS: River on PostgreSQL verified by an autonomous Go harness\n'
