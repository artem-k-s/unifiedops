#!/usr/bin/env bash
# Produce a source-only Linux installation kit from a reviewed commit, never the work tree.
set -euo pipefail
cd "$(dirname "$0")/../.."
commit=$(git rev-parse --verify HEAD)
# Every migration shipped in the kit is pinned by its committed content. A missing
# or edited historical migration must fail before any archive bytes are emitted.
pinned=(
    "go-deployment/configs/migrations/027_audit_persistence.sql f5f1610453d0f729770a8f38d74410d90b6bd5347791150b82d4a4be1c79e8e2"
    "go-deployment/configs/migrations/029_service_restart_delivery.sql 96121fa005b75765c0564aaa8ae85721379689427c59edefef87e53a59837dd3"
)
for entry in "${pinned[@]}"; do
    migration=${entry% *}
    expected=${entry##* }
    if ! git show "$commit:$migration" | sha256sum | grep -Fxq "$expected  -"; then
        echo "Missing or changed migration $migration" >&2
        exit 1
    fi
done
files=(VERSION go-deployment/{Dockerfile.postgres,Dockerfile.postgres.dockerignore,docker-compose.production.yml,docker-compose.build-ca.yml,PILOT.md}
       go-deployment/configs/{init-db.sql,migrations/026_agent_credentials.sql} "${pinned[@]%% *}"
       go-deployment/ops/{pilot.sh,pilot-lock.sh,pilot.cron,pilot-role.sql,pilot-backup.sh,postgres-snapshot.sh}
       control-plane-go/{Dockerfile,.dockerignore,go.mod,go.sum} pki/generate-certs.sh)
while IFS= read -r -d '' path; do
    case "$path" in
        *_test.go) continue ;;
        control-plane-go/api/*.go|control-plane-go/cmd/*.go|control-plane-go/internal/*.go) files+=("$path") ;;
        control-plane-go/templates/*.html|control-plane-go/static/*.html|control-plane-go/static/*.js|control-plane-go/static/*.css) files+=("$path") ;;
    esac
done < <(git ls-tree -rz --name-only "$commit" -- control-plane-go)
git archive --format=tar.gz --prefix=unifiedops/ "$commit" -- "${files[@]}"
