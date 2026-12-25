#!/usr/bin/env bash
# Produce a source-only Linux installation kit from the checked-out commit, never the work tree.
#
# Usage: pilot-archive.sh [EXPECTED_COMMIT]
#
# The kit is not signed here: signing is a separate owner-run release step
# (see PILOT.md). This script only guarantees that the bytes are the ones of a
# clean, named commit and that every shipped SQL file matches its pinned digest.
set -euo pipefail
cd "$(dirname "$0")/../.."
fail() { echo "$*" >&2; exit 1; }

commit=$(git rev-parse --verify HEAD) || fail 'Cannot resolve HEAD'
expected_commit=${1:-}
if [[ -n $expected_commit && $commit != "$expected_commit" ]]; then
    fail "HEAD is $commit but $expected_commit was requested"
fi
# A dirty work tree means the operator may test one tree and package another.
if [[ -n $(git status --porcelain --untracked-files=no) ]]; then
    fail 'Refusing to package a dirty work tree: commit or stash tracked changes first'
fi

# Every SQL file shipped in the kit is pinned by the SHA-256 of its committed
# blob: the fresh schema, every migration and the least-privilege role policy. The
# digest is taken from `git show`, never from the work tree, because a Windows
# checkout applies CRLF conversion and would pin the wrong bytes. A missing or
# edited file must abort before any archive bytes are emitted.
pinned=(
    "go-deployment/configs/init-db.sql 47ed10446f96c0db3b72fb515976b7bc2fd285b287ceaa3d1dbb799d8c4a0ba6"
    "go-deployment/configs/migrations/026_agent_credentials.sql a7b9812e48d9eea51524255982dcdd2f04fb4eed524869f549f5ccd88771143a"
    "go-deployment/configs/migrations/027_audit_persistence.sql f5f1610453d0f729770a8f38d74410d90b6bd5347791150b82d4a4be1c79e8e2"
    "go-deployment/configs/migrations/029_service_restart_delivery.sql 96121fa005b75765c0564aaa8ae85721379689427c59edefef87e53a59837dd3"
    "go-deployment/ops/pilot-role.sql 316ec24572273715a4645f8df593323a61651425192de6b2cdfbd3e5cc749370"
)
for entry in "${pinned[@]}"; do
    path=${entry% *}
    expected=${entry##* }
    # Compare in a variable: `sha256sum | grep -q` under pipefail can report a
    # mismatch when grep exits early and sha256sum receives SIGPIPE.
    digest=$(git show "$commit:$path" | sha256sum | cut -d' ' -f1) || fail "Cannot read $path from $commit"
    if [[ $digest != "$expected" ]]; then
        fail "Missing or changed migration $path"
    fi
done

sources=$(mktemp)
trap 'rm -f -- "$sources"' EXIT
git ls-tree -rz --name-only "$commit" -- control-plane-go >"$sources" ||
    fail 'Cannot list control-plane-go sources'
# An empty listing would silently produce a kit without any Go sources.
[[ -s $sources ]] || fail 'No control-plane-go sources listed for this commit'
files=(VERSION go-deployment/{Dockerfile.postgres,Dockerfile.postgres.dockerignore,docker-compose.production.yml,docker-compose.build-ca.yml,PILOT.md}
       "${pinned[@]%% *}"
       go-deployment/ops/{pilot.sh,pilot-lock.sh,pilot.cron,pilot-backup.sh,postgres-snapshot.sh}
       control-plane-go/{Dockerfile,.dockerignore,go.mod,go.sum} pki/generate-certs.sh)
while IFS= read -r -d '' path; do
    case "$path" in
        *_test.go) continue ;;
        control-plane-go/api/*.go|control-plane-go/cmd/*.go|control-plane-go/internal/*.go) files+=("$path") ;;
        control-plane-go/templates/*.html|control-plane-go/static/*.html|control-plane-go/static/*.js|control-plane-go/static/*.css) files+=("$path") ;;
    esac
done <"$sources"

echo "Packaged commit: $commit" >&2
git archive --format=tar.gz --prefix=unifiedops/ "$commit" -- "${files[@]}"
