#!/usr/bin/env bash
# B-08 - SIS: isolation of logical databases and roles, independent restore of one
# database, transfer to a separate instance by configuration, explicit degradation.
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
# Cloud runner only (Docker is available on ubuntu-24.04). No product code is changed
# and no native runner is used. All credentials are ephemeral and are never printed.
set -uo pipefail

IMG="postgres:16-alpine"
SUFFIX="$$"
PG1="e0-b08-pg1-${SUFFIX}"
PG2="e0-b08-pg2-${SUFFIX}"
NET="e0-b08-net-${SUFFIX}"
ROOT="$(mktemp -d /tmp/e0-b08.XXXXXX)"

fail() { printf 'B-08: FAIL: %s\n' "$*" >&2; exit 1; }
ok() { printf 'B-08: OK: %s\n' "$*"; }
step() { printf 'B-08: -- %s\n' "$*"; }

cleanup() {
  docker rm -f "$PG1" "$PG2" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  rm -rf -- "$ROOT"
}
trap cleanup EXIT INT TERM

command -v docker >/dev/null 2>&1 || fail "docker is not available in this runner"

SUPERPW="$(openssl rand -hex 16)"
ROLEPW="$(openssl rand -hex 16)"

wait_ready() {
  local name=$1 i
  for i in $(seq 1 90); do
    if docker exec "$name" pg_isready -U postgres -q >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  docker logs --tail 30 "$name" >&2 2>&1 || true
  return 1
}

# Fingerprint of the test table read as the superuser: count and an order-stable hash.
fp() {
  local name=$1 db=$2
  docker exec "$name" psql -X -q -tA -U postgres -d "$db" \
    -c "SELECT count(*) || ':' || coalesce(md5(string_agg(t::text, '|' ORDER BY id)), '') FROM audit_events_local t;" 2>/dev/null
}

# Negative test helper: the command must fail with a permission/access error.
expect_denied() {
  local desc=$1
  shift
  if "$@" >"$ROOT/neg.out" 2>"$ROOT/neg.err"; then
    fail "${desc}: access unexpectedly succeeded"
  fi
  if ! grep -qiE 'permission denied|access denied|does not exist|not permitted|not allowed' "$ROOT/neg.err"; then
    fail "${desc}: failed for an unexpected reason: $(head -n 1 "$ROOT/neg.err")"
  fi
  ok "${desc}: denied ($(head -n 1 "$ROOT/neg.err" | cut -c1-140))"
}

step "starting two PostgreSQL instances (${IMG})"
docker pull -q "$IMG" >/dev/null 2>"$ROOT/pull.err" || fail "cannot pull ${IMG}: $(tail -n 2 "$ROOT/pull.err")"
docker network create "$NET" >/dev/null 2>&1 || fail "cannot create docker network"
docker run -d --name "$PG1" --network "$NET" -p 55432:5432 \
  -e POSTGRES_PASSWORD="$SUPERPW" "$IMG" >/dev/null 2>&1 || fail "cannot start the first PostgreSQL instance"
wait_ready "$PG1" || fail "the first PostgreSQL instance did not become ready"
ok "first PostgreSQL instance is ready"

step "creating two isolated roles and two logical databases"
docker exec -i "$PG1" psql -X -q -v ON_ERROR_STOP=1 -U postgres -d postgres >"$ROOT/ddl.log" 2>&1 <<SQL || fail "cannot create roles and databases: $(tail -n 3 "$ROOT/ddl.log")"
CREATE ROLE app_a LOGIN PASSWORD '${ROLEPW}';
CREATE ROLE app_b LOGIN PASSWORD '${ROLEPW}';
CREATE DATABASE db_a OWNER app_a;
CREATE DATABASE db_b OWNER app_b;
REVOKE CONNECT ON DATABASE db_a FROM PUBLIC;
REVOKE CONNECT ON DATABASE db_b FROM PUBLIC;
GRANT CONNECT ON DATABASE db_a TO app_a;
GRANT CONNECT ON DATABASE db_b TO app_b;
SQL
ok "roles app_a/app_b and databases db_a/db_b created"

as_role() {
  local container=$1 role=$2 db=$3
  shift 3
  docker exec -i -e PGPASSWORD="$ROLEPW" "$container" \
    psql -X -q -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$role" -d "$db" "$@"
}

for pair in "app_a db_a A" "app_b db_b B"; do
  set -- $pair
  as_role "$PG1" "$1" "$2" >"$ROOT/seed.log" 2>&1 <<SQL || fail "role $1 cannot initialize its own database $2: $(tail -n 3 "$ROOT/seed.log")"
CREATE TABLE audit_events_local (id integer PRIMARY KEY, tenant text NOT NULL, payload text NOT NULL);
INSERT INTO audit_events_local (id, tenant, payload) VALUES
  (1, '$3', 'first event of tenant $3'),
  (2, '$3', 'second event of tenant $3'),
  (3, '$3', 'third event of tenant $3');
SQL
done
ok "each role owns and populated only its own database"

step "negative role and database isolation"
expect_denied "role app_a cannot connect to db_b" \
  as_role "$PG1" app_a db_b -tAc 'SELECT 1'
expect_denied "role app_b cannot connect to db_a" \
  as_role "$PG1" app_b db_a -tAc 'SELECT 1'
expect_denied "role app_a cannot SET ROLE app_b" \
  as_role "$PG1" app_a db_a -tAc 'SET ROLE app_b'
expect_denied "role app_b cannot SET ROLE app_a" \
  as_role "$PG1" app_b db_b -tAc 'SET ROLE app_a'

step "restoring one database independently"
FP_A="$(fp "$PG1" db_a)"
FP_B="$(fp "$PG1" db_b)"
[ -n "$FP_A" ] && [ -n "$FP_B" ] || fail "cannot read database fingerprints"
[ "$FP_A" != "$FP_B" ] || fail "the two databases contain identical data, isolation is not demonstrable"
ok "db_a fingerprint ${FP_A}, db_b fingerprint ${FP_B}"

docker exec "$PG1" sh -c 'pg_dump -U postgres -Fc db_a > /tmp/db_a.dump' >"$ROOT/dump.log" 2>&1 \
  || fail "pg_dump of db_a failed: $(tail -n 3 "$ROOT/dump.log")"
docker exec -e PGPASSWORD="$ROLEPW" "$PG1" psql -X -q -h 127.0.0.1 -U app_a -d db_a \
  -c 'TRUNCATE audit_events_local;' >"$ROOT/trunc.log" 2>&1 || fail "cannot simulate data loss in db_a"
[ "$(fp "$PG1" db_a)" = "0:" ] || fail "db_a was not emptied, restore scenario is invalid"

docker exec "$PG1" sh -c 'createdb -U postgres -O app_a db_a_restored && pg_restore -U postgres -d db_a_restored --no-owner /tmp/db_a.dump' >"$ROOT/restore.log" 2>&1 \
  || fail "restore of db_a into a separate database failed: $(tail -n 3 "$ROOT/restore.log")"
[ "$(fp "$PG1" db_a_restored)" = "$FP_A" ] || fail "restored copy of db_a differs from the source"
[ "$(fp "$PG1" db_b)" = "$FP_B" ] || fail "db_b changed while db_a was restored"
ok "restore of db_a reproduced its content and left db_b untouched"

docker exec "$PG1" psql -X -q -v ON_ERROR_STOP=1 -U postgres -d db_a \
  -c 'DROP TABLE audit_events_local;' >"$ROOT/drop.log" 2>&1 || fail "cannot simulate damage in db_a"
docker exec "$PG1" sh -c 'pg_restore -U postgres -d db_a --no-owner /tmp/db_a.dump' >"$ROOT/inplace.log" 2>&1 \
  || fail "in-place restore of db_a failed: $(tail -n 3 "$ROOT/inplace.log")"
[ "$(fp "$PG1" db_a)" = "$FP_A" ] || fail "in-place restore of db_a produced different content"
[ "$(fp "$PG1" db_b)" = "$FP_B" ] || fail "db_b changed during the in-place restore of db_a"
ok "in-place restore of db_a did not affect db_b"

step "moving one database to a separate instance by configuration only"
docker run -d --name "$PG2" --network "$NET" -p 55433:5432 \
  -e POSTGRES_PASSWORD="$SUPERPW" "$IMG" >/dev/null 2>&1 || fail "cannot start the second PostgreSQL instance"
wait_ready "$PG2" || fail "the second PostgreSQL instance did not become ready"
docker exec -i "$PG2" psql -X -q -v ON_ERROR_STOP=1 -U postgres -d postgres >"$ROOT/ddl2.log" 2>&1 <<SQL || fail "cannot prepare the second instance: $(tail -n 3 "$ROOT/ddl2.log")"
CREATE ROLE app_a LOGIN PASSWORD '${ROLEPW}';
CREATE DATABASE db_a OWNER app_a;
SQL
docker cp "$PG1:/tmp/db_a.dump" "$ROOT/db_a.dump" >/dev/null 2>&1 || fail "cannot copy the db_a dump out of the first instance"
docker cp "$ROOT/db_a.dump" "$PG2:/tmp/db_a.dump" >/dev/null 2>&1 || fail "cannot copy the db_a dump to the second instance"
docker exec "$PG2" sh -c 'pg_restore -U postgres -d db_a --no-owner /tmp/db_a.dump' >"$ROOT/move.log" 2>&1 \
  || fail "restore of db_a on the second instance failed: $(tail -n 3 "$ROOT/move.log")"
[ "$(fp "$PG2" db_a)" = "$FP_A" ] || fail "db_a on the second instance differs from the source"
docker exec "$PG2" psql -X -q -tA -U postgres -d postgres -c "SELECT datname FROM pg_database WHERE datname = 'db_b';" \
  | grep -q db_b && fail "db_b was transferred together with db_a, the move is not independent"
ok "db_a moved to a second instance by configuration; db_b was not moved"

step "explicit degradation when the instance that hosts the databases fails"
if ! docker exec -e PGPASSWORD="$ROLEPW" "$PG2" psql -X -q -tA -h "$PG1" -U app_a -d db_a -c 'SELECT 1' >/dev/null 2>"$ROOT/up.err"; then
  fail "the second instance cannot reach the first one before the failure drill: $(head -n 1 "$ROOT/up.err")"
fi
docker stop "$PG1" >/dev/null 2>&1 || fail "cannot stop the first PostgreSQL instance"
if docker exec -e PGPASSWORD="$ROLEPW" "$PG2" psql -X -q -tA -h "$PG1" -U app_a -d db_a -c 'SELECT 1' >"$ROOT/down.out" 2>"$ROOT/down.err"; then
  fail "a query against the stopped instance reported success (silent degradation)"
fi
[ -s "$ROOT/down.err" ] || fail "the stopped instance produced no error message (silent degradation)"
DOWN_MSG="$(head -n 1 "$ROOT/down.err" | cut -c1-160)"
grep -qiE 'could not connect|connection refused|timeout|no route|could not translate|server closed' "$ROOT/down.err" \
  || fail "unexpected error for the stopped instance: ${DOWN_MSG}"
ok "failure is explicit, not silent (${DOWN_MSG})"
if docker exec -e PGPASSWORD="$ROLEPW" "$PG2" psql -X -q -tA -h "$PG1" -U app_b -d db_b -c 'SELECT 1' >/dev/null 2>"$ROOT/down_b.err"; then
  fail "db_b also reported success after its instance stopped (silent degradation)"
fi
ok "both logical databases fail loudly with the shared instance (documented failure domain, not hidden)"

printf 'B-08: PASS: logical database/role isolation, independent single-database restore, configuration-only move and explicit degradation verified\n'
