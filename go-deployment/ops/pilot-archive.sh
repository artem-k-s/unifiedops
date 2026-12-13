#!/usr/bin/env bash
# Produce a source-only Linux installation kit from a reviewed commit, never the work tree.
set -euo pipefail
cd "$(dirname "$0")/../.."
commit=$(git rev-parse --verify HEAD)
files=(VERSION go-deployment/{Dockerfile.postgres,Dockerfile.postgres.dockerignore,docker-compose.production.yml,docker-compose.build-ca.yml,PILOT.md}
       go-deployment/configs/{init-db.sql,migrations/026_agent_credentials.sql}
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
