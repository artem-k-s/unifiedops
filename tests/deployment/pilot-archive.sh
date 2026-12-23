#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bash go-deployment/ops/pilot-archive.sh >"$work/kit.tar.gz"
tar -tzf "$work/kit.tar.gz" >"$work/list"
if grep -E '(^|/)(\.env[^/]*|bin|testdata|infra-agent)(/|$)|\.(pem|key|exe|pgdump|gpg)$' "$work/list"; then exit 1; fi
tar -xzf "$work/kit.tar.gz" -C "$work"
repo=$PWD
cd "$work/unifiedops"
test -f control-plane-go/cmd/server/main.go
migration=go-deployment/configs/migrations/027_audit_persistence.sql
test -s go-deployment/configs/migrations/026_agent_credentials.sql
git -C "$repo" show "HEAD:$migration" >"$work/expected.sql"
test -s "$migration"
cmp "$work/expected.sql" "$migration"

# Substitute only the committed 027 blob and exercise the real packaging gate.
reject_payload() (
    export payload="$work/invalid.sql"
    # shellcheck disable=SC2317  # Called by the child Bash process.
    git() {
        if [[ $1 == show && $2 == *:"$migration" ]]; then
            cat "$payload"
        else
            command git "$@"
        fi
    }
    export -f git
    if bash "$repo/go-deployment/ops/pilot-archive.sh" >"$work/rejected.tar.gz" 2>"$work/error"; then
        echo 'Packaged invalid migration 027' >&2
        exit 1
    fi
    grep -Fxq 'Missing or changed migration 027' "$work/error"
    test ! -s "$work/rejected.tar.gz"
)
reject_payload
{ echo 'SELECT 1;'; cat "$migration"; } >"$work/invalid.sql"
reject_payload
test -f go-deployment/ops/pilot-backup.sh
test -f pki/generate-certs.sh
PILOT_DIR="$work/runtime" docker compose -f go-deployment/docker-compose.production.yml config -q
bash "$repo/tests/deployment/pilot-smoke.sh" archive "$PWD"
# Upgrade mode resolves the kit relative to the harness. Only the historical
# 025 fixture comes from Git. Both migrations and the role policy come from the kit.
mkdir -p tests/deployment
cp "$repo/tests/deployment/pilot-smoke.sh" tests/deployment/
GIT_DIR=$(git -C "$repo" rev-parse --absolute-git-dir) bash tests/deployment/pilot-smoke.sh upgrade
