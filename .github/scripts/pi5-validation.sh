#!/usr/bin/env bash
set -euo pipefail
umask 077

pg_bin=/usr/lib/postgresql/17/bin

cleanup() {
  local root=${PI5_PG_ROOT:-}
  [[ -n "$root" ]] || return 0
  [[ "$root" =~ ^/tmp/unifiedops-pi5\.[a-zA-Z0-9]{8}$ ]] || return 1
  [[ -d "$root" ]] || return 0
  [[ ! -L "$root" && -O "$root" ]] || return 1
  if [[ -f "$root/data/postmaster.pid" ]]; then
    "$pg_bin/pg_ctl" -D "$root/data" -m fast -w -t 25 stop ||
      "$pg_bin/pg_ctl" -D "$root/data" -m immediate -w -t 15 stop || return 1
  fi
  rm -rf -- "$root"
}

if [[ ${1:-} == --cleanup ]]; then
  cleanup
  exit
fi

test "${RUNNER_NAME:-}" = pi5
test "$(uname -m)" = aarch64
test "$(id -un)" = uoci
test "$(git rev-parse HEAD)" = "$VALIDATION_SHA"
test -z "$(git status --porcelain)"

reports="$RUNNER_TEMP/unifiedops-pi5-results-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT"
mkdir "$reports"
{
  printf 'runner=%s\narchitecture=%s\nsha=%s\n' "$RUNNER_NAME" "$(uname -m)" "$(git rev-parse HEAD)"
  go version
  protoc --version
  protoc-gen-go --version
  protoc-gen-go-grpc --version
  "$pg_bin/postgres" --version
} > "$reports/environment.txt"
cat "$reports/environment.txt"

run_check() {
  local name=$1
  local code=0
  shift
  "$@" 2>&1 | tee "$reports/$name.log" || code=$?
  printf '%s\t%s\n' "$name" "$code" | tee -a "$reports/exit-codes.tsv"
  return "$code"
}

unset TEST_DATABASE_URL PGPASSWORD PGHOST PGPORT PGUSER PGDATABASE PGSERVICE PGSERVICEFILE PGOPTIONS
export GOFLAGS=-mod=readonly
run_check check make check
run_check build make build
run_check test-smoke make test-smoke
run_check proto-check make proto-check

trap 'result=$?; cleanup || result=1; exit "$result"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
PI5_PG_ROOT=$(mktemp -d /tmp/unifiedops-pi5.XXXXXXXX)
printf 'PI5_PG_ROOT=%s\n' "$PI5_PG_ROOT" >> "$GITHUB_ENV"
mkdir "$PI5_PG_ROOT/socket"

# The private socket directory gives this port a separate namespace. TCP is disabled.
port=$((20000 + RANDOM % 20000))
PGPASSWORD=$(openssl rand -hex 32)
export PGPASSWORD
printf '::add-mask::%s\n' "$PGPASSWORD"
printf '%s\n' "$PGPASSWORD" > "$PI5_PG_ROOT/password"
"$pg_bin/initdb" -D "$PI5_PG_ROOT/data" -U aidevops \
  --auth=scram-sha-256 --pwfile="$PI5_PG_ROOT/password" --no-locale --encoding=UTF8
rm -- "$PI5_PG_ROOT/password"
"$pg_bin/pg_ctl" -D "$PI5_PG_ROOT/data" -l "$PI5_PG_ROOT/postgres.log" \
  -o "-c listen_addresses= -k $PI5_PG_ROOT/socket -p $port" -w -t 30 start

export PGHOST="$PI5_PG_ROOT/socket" PGPORT="$port" PGUSER=aidevops
"$pg_bin/createdb" aidevops_test
"$pg_bin/psql" -X -v ON_ERROR_STOP=1 -d aidevops_test -f go-deployment/configs/init-db.sql
export TEST_DATABASE_URL="postgresql://aidevops@localhost:$port/aidevops_test?host=$PGHOST&sslmode=disable"

run_check test-all make test-all
grep -q -- '--- PASS: TestDockerInventoryQueries ' "$reports/test-all.log"
grep -q -- '--- PASS: TestOrganizationTenantScope ' "$reports/test-all.log"
run_check test-coverage make test-coverage
cp coverage.html coverage.txt "$reports/"
run_check git-diff-check git diff --check
run_check clean-tracked-tree git diff --exit-code HEAD
