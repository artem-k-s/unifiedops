#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
fail() { echo "pilot-archive: $*" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bash go-deployment/ops/pilot-archive.sh >"$work/kit.tar.gz" || fail 'packaging the kit failed'
tar -tzf "$work/kit.tar.gz" >"$work/list" || fail 'kit is not a readable tarball'
if grep -E '(^|/)(\.env[^/]*|bin|testdata|infra-agent|infra-agent-go)(/|$)|\.(pem|key|exe|pgdump|gpg|crt|p12|pfx|tar|tgz)$' "$work/list"; then fail 'kit contains a forbidden path'; fi
tar -xzf "$work/kit.tar.gz" -C "$work" || fail 'kit cannot be extracted'
repo=$PWD
cd "$work/unifiedops"
[[ -f control-plane-go/cmd/server/main.go ]] || fail 'kit is missing control-plane-go/cmd/server/main.go'
migration=go-deployment/configs/migrations/027_audit_persistence.sql
migration029=go-deployment/configs/migrations/029_service_restart_delivery.sql
[[ -s go-deployment/configs/migrations/026_agent_credentials.sql ]] || fail 'kit is missing migration 026'
git -C "$repo" show "HEAD:$migration" >"$work/expected.sql" || fail "cannot read $migration from the commit"
[[ -s "$migration" ]] || fail "kit is missing $migration"
cmp "$work/expected.sql" "$migration" || fail "kit $migration differs from the commit"
# The kit must also carry the additive delivery migration byte for byte.
git -C "$repo" show "HEAD:$migration029" >"$work/expected029.sql" || fail "cannot read $migration029 from the commit"
[[ -s "$migration029" ]] || fail "kit is missing $migration029"
cmp "$work/expected029.sql" "$migration029" || fail "kit $migration029 differs from the commit"

# Substitute one committed migration blob at a time and exercise the real gate.
reject_payload() (
    target=$1
    expected_message=$2
    export payload="$work/invalid.sql"
    # The child bash runs the packaging script, so the substitution target must be
    # exported: a shell-local variable is unbound there and set -u aborts the run.
    export SUBSTITUTE_TARGET="$target"
    # shellcheck disable=SC2317  # Called by the child Bash process.
    git() {
        if [[ $1 == show && $2 == *:"$SUBSTITUTE_TARGET" ]]; then
            cat "$payload"
        else
            command git "$@"
        fi
    }
    export -f git
    if bash "$repo/go-deployment/ops/pilot-archive.sh" >"$work/rejected.tar.gz" 2>"$work/error"; then
        echo "Packaged invalid migration $target" >&2
        exit 1
    fi
    grep -Fxq "$expected_message" "$work/error" || {
        echo "unexpected packaging failure for $target:" >&2
        cat "$work/error" >&2
        exit 1
    }
    test ! -s "$work/rejected.tar.gz"
)
{ echo 'SELECT 1;'; cat "$migration"; } >"$work/invalid.sql"
reject_payload "$migration" 'Missing or changed migration go-deployment/configs/migrations/027_audit_persistence.sql'
{ echo 'SELECT 1;'; cat "$migration029"; } >"$work/invalid.sql"
reject_payload "$migration029" 'Missing or changed migration go-deployment/configs/migrations/029_service_restart_delivery.sql'
[[ -f go-deployment/ops/pilot-backup.sh ]] || fail 'kit is missing pilot-backup.sh'
[[ -f pki/generate-certs.sh ]] || fail 'kit is missing pki/generate-certs.sh'
PILOT_DIR="$work/runtime" docker compose -f go-deployment/docker-compose.production.yml config -q ||
    fail 'kit compose file is not valid'
bash "$repo/tests/deployment/pilot-smoke.sh" archive "$PWD" || fail 'archive-mode smoke failed'
# Upgrade mode resolves the kit relative to the harness. Only the historical
# 025 fixture comes from Git. All migrations and the role policy come from the kit.
mkdir -p tests/deployment
cp "$repo/tests/deployment/pilot-smoke.sh" tests/deployment/
GIT_DIR=$(git -C "$repo" rev-parse --absolute-git-dir) bash tests/deployment/pilot-smoke.sh upgrade ||
    fail 'upgrade-mode smoke failed'
echo 'Pilot kit packaging and both smoke modes: PASS'
