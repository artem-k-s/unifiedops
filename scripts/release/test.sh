#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
v=$(<VERSION)
sha=$(git rev-parse HEAD)
src=${RELEASE_OUT:-$PWD/dist/v$v}
work=$(mktemp -d)
export GNUPGHOME="$work/gnupg"
mkdir -m 700 "$GNUPGHOME"
trap 'gpgconf --kill gpg-agent || true; rm -rf -- "$work"' EXIT
reject() { if "$@" >"$work/negative.log" 2>&1; then echo 'Unexpected verification success' >&2; exit 1; fi; }
reject python3 scripts/release/manifest.py version 01.2.3
reject python3 scripts/release/manifest.py version 1.0.0-00
reject env RELEASE_TAG=v0.0.0-invalid RELEASE_OUT="$work/unused" bash scripts/release/build.sh
fixture=(gpg --batch --pinentry-mode loopback --passphrase '' --faked-system-time "$(( $(date +%s) - 172800 ))")
"${fixture[@]}" --quick-generate-key 'UO test only <fixture@example.invalid>' ed25519 cert 5y
fingerprint=$(gpg --with-colons --list-keys | awk -F: '$1=="fpr"{print $10;exit}')
"${fixture[@]}" --quick-add-key "$fingerprint" ed25519 sign 1d
"${fixture[@]}" --quick-add-key "$fingerprint" ed25519 sign 1y
mapfile -t keys < <(gpg --with-colons --list-keys | awk -F: '$1=="fpr"{print $10}')
gpg --armor --export "$fingerprint" >"$work/test.asc"
# Disposable signature stays outside the upload directory.
mkdir "$work/signed"
cp "$src"/* "$work/signed/"
verify=(python3 scripts/release/verify.py "$work/signed" --key "$work/test.asc" --fingerprint "$fingerprint" --version "$v" --commit "$sha")
reject "${verify[@]}"
"${fixture[@]}" --armor --local-user "${keys[1]}!" --detach-sign "$work/signed/SHA256SUMS"
reject "${verify[@]}"
grep -Eq 'Invalid signature status|Invalid signing subkey' "$work/negative.log"
mv "$work/signed/SHA256SUMS.asc" "$work/expired.asc"
bash scripts/release/sign.sh "$work/signed" "${keys[2]}"
reject "${verify[@]}" --stage "$work/uninitialized" --state "$work/history" --target linux-amd64
"${verify[@]}" --bootstrap --state "$work/install.db" --stage "$work/install" --target linux-amd64
test "$("$work/install/infra-agent" --version)" = "$v $sha"
cp "$work/install/control-plane-go/release/control-plane" "$work/control-plane"
chmod +x "$work/control-plane"
test "$("$work/control-plane" --version)" = "$v $sha"
if [[ ${RELEASE_IMAGE_TEST:-0} == 1 ]]; then
    image=$(docker build --quiet --target packaged "$work/install/control-plane-go")
    test "$(docker run --rm --network none --entrypoint /app/control-plane "$image" --version)" = "$v $sha"
    test "$(docker run --rm --network none --entrypoint sha256sum "$image" /app/control-plane | cut -d' ' -f1)" = \
        "$(sha256sum "$work/control-plane" | cut -d' ' -f1)"
fi
"${verify[@]}" --bootstrap --state "$work/arm.db" --stage "$work/arm" --target linux-arm64
cmp "$work/arm/infra-agent" "$src/unifiedops-$v-infra-agent-linux-arm64"
"${verify[@]}" --bootstrap --state "$work/windows.db" --stage "$work/windows" --target windows-amd64
cmp "$work/windows/control-plane.exe" "$src/unifiedops-$v-control-plane-windows-amd64.exe"
reject "${verify[@]}" --fingerprint 0000000000000000000000000000000000000000
reject "${verify[@]}" --commit 0000000000000000000000000000000000000000
reject "${verify[@]}" --version 1.0.0
python3 scripts/release/verify.py --finish installed --reservation 1 --state "$work/install.db" --version "$v" --commit "$sha"
# Synthetic reports exercise the archive format only, never uploaded as evidence.
mkdir "$work"/{reports,approvals,archive}
cp "$src/SHA256SUMS" "$work/reports/"
echo "$sha" >"$work/reports/revision"
echo '{"reproduce":"success","scan":"success"}' >"$work/reports/gates.json"
for report in binaries sbom; do echo '{"Results":[{}]}' >"$work/reports/$report.json"; done
echo fixture >"$work/reports/scanned"
cp "$work/test.asc" "$work/approvals/public.asc"
for doc in approval provenance ci; do echo fixture >"$work/approvals/$doc.txt"; done
archive=(bash scripts/release/archive-evidence.sh "$work/signed" "$src" "$work/reports" "$work/approvals" "$work/archive")
"${archive[@]}"
reject "${archive[@]}"
chmod 700 "$work/archive/$sha"
(cd "$work/archive/$sha" && sha256sum -c INDEX.sha256)
reject "${verify[@]}" --bootstrap --state "$work/install.db" --stage "$work/install" --target linux-amd64
reject "${verify[@]}" --stage "$work/replay" --state "$work/install.db" --target linux-amd64
grep -q 'Downgrade or replay' "$work/negative.log"
reject "${verify[@]}" --stage "$work/replay" --state "$work/install.db" --target linux-amd64 --rollback OPS-1
python3 scripts/release/test_policy.py
gpg --batch --passphrase '' --quick-generate-key 'Unknown <other@example.invalid>' ed25519 cert 5y
gpg --armor --export other@example.invalid >"$work/unknown.asc"
reject "${verify[@]}" --key "$work/unknown.asc"
printf 'key 2\nrevkey\ny\n0\n\ny\nsave\n' | gpg --batch --no-tty --command-fd 0 --edit-key "$fingerprint"
gpg --armor --export "$fingerprint" >"$work/sub-revoked.asc"
reject "${verify[@]}" --key "$work/sub-revoked.asc"
grep -Eq 'Invalid signing subkey|Invalid signature status' "$work/negative.log"
sed 's/^://' "$GNUPGHOME/openpgp-revocs.d/$fingerprint.rev" | gpg --batch --import
gpg --armor --export "$fingerprint" >"$work/revoked.asc"
reject "${verify[@]}" --key "$work/revoked.asc"
grep -q 'Invalid certification root' "$work/negative.log"
printf 'modified'  >>"$work/signed/unifiedops-$v-infra-agent-windows-amd64.exe"
reject "${verify[@]}" --bootstrap --state "$work/invalid.db" --stage "$work/invalid" --target linux-amd64
test ! -e "$work/invalid"
printf 'changed' >>"$work/signed/SHA256SUMS"
reject "${verify[@]}"
echo 'Release verification and negative tests: PASS'
