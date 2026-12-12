#!/usr/bin/env bash
# Inputs are operator-controlled directories on the independent verification host.
set -euo pipefail
umask 077
[[ $# == 5 ]] || { echo "Usage: $0 SIGNED_BUNDLE REBUILD REPORTS APPROVALS_DIR ARCHIVE_ROOT" >&2; exit 2; }
bundle=$1 rebuild=$2 reports=$3 approvals=$4 root=$5
sha=$(cat "$reports/revision")
[[ $sha =~ ^[0-9a-f]{40}$ ]]
cmp "$bundle/SHA256SUMS" "$reports/SHA256SUMS"
cmp "$bundle/SHA256SUMS" "$rebuild/SHA256SUMS"
for dir in "$bundle" "$rebuild"; do
    (cd "$dir" && sha256sum --strict -c SHA256SUMS)
done
jq -e --arg sha "$sha" '.commit==$sha' "$bundle/release.json" >/dev/null
jq -e '.reproduce=="success" and .scan=="success"' "$reports/gates.json" >/dev/null
for report in binaries sbom; do
    jq -e '(.Results | length)>0' "$reports/$report.json" >/dev/null
done
dest=$root/$sha
mkdir -m 700 "$dest"
for input in "$bundle"/{SHA256SUMS,SHA256SUMS.asc,release.json,sbom.cdx.json,RELEASE-NOTES.md} \
             "$reports"/{revision,gates.json,scanned,binaries.json,sbom.json} \
             "$approvals"/{approval.txt,provenance.txt,ci.txt,public.asc}; do
    test -s "$input"
    install -m 400 "$input" "$dest/"
done
(cd "$dest" && sha256sum -- * > INDEX.sha256 && sha256sum --strict -c INDEX.sha256)
chmod 400 "$dest/INDEX.sha256"
chmod 500 "$dest"
