#!/usr/bin/env bash
# Build only reviewed sources at HEAD, even in a checkout with ignored local files.
set -euo pipefail
cd "$(dirname "$0")/../.."
export LC_ALL=C TZ=UTC GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS='' GOWORK=off GOENV=off
unset GOEXPERIMENT GOAMD64 GOARM64
commit=$(git rev-parse HEAD)
version=$(git show HEAD:VERSION)
python3 scripts/release/manifest.py version "$version"
if [[ -n ${RELEASE_TAG:-} && $RELEASE_TAG != "v$version" ]]; then
    echo 'Release tag differs from VERSION' >&2; exit 1
fi
git diff --quiet HEAD -- || { echo 'Commit tracked changes before building' >&2; exit 1; }
go_version=$(sed -n 's/^FROM golang:\([0-9.]*\)-alpine@.*/go\1/p' control-plane-go/Dockerfile)
[[ $(go env GOVERSION) == "$go_version" ]] || { echo "Use $go_version" >&2; exit 1; }
out=${RELEASE_OUT:-$PWD/dist/v$version}
mkdir -p "$(dirname "$out")"
[[ ! -e $out && ! -L $out ]] || { echo 'Choose an unused release directory' >&2; exit 1; }
stage=$(mktemp -d "$(dirname "$out")/.release.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
mkdir "$stage/src" "$stage/out"
git archive "$commit" Makefile VERSION control-plane-go/{go.mod,go.sum,cmd,internal,api} \
    infra-agent-go/{go.mod,go.sum,cmd,internal,pkg} | tar -x -C "$stage/src"
for target in linux-amd64 linux-arm64 windows-amd64; do
    suffix=
    if [[ $target == windows-* ]]; then suffix=.exe; fi
    GOOS=${target%-*} GOARCH=${target#*-} make -C "$stage/src" build REVISION="$commit" BIN_DIR=bin
    for app in control-plane infra-agent; do
        mv "$stage/src/bin/$app$suffix" "$stage/out/unifiedops-$version-$app-$target$suffix"
    done
done
bash go-deployment/ops/pilot-archive.sh >"$stage/out/unifiedops-$version-pilot.tar.gz"
cp docs/releases/"$version".md "$stage/out/RELEASE-NOTES.md"
python3 scripts/release/manifest.py build "$version" "$commit" "$stage/out"
mv -T "$stage/out" "$out"
echo "Unsigned candidate: $out"
