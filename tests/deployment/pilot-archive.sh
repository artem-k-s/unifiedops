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
test -f go-deployment/configs/migrations/026_agent_credentials.sql
test -f go-deployment/ops/pilot-backup.sh
test -f pki/generate-certs.sh
PILOT_DIR="$work/runtime" docker compose -f go-deployment/docker-compose.production.yml config -q
bash "$repo/tests/deployment/pilot-smoke.sh" archive "$PWD"
