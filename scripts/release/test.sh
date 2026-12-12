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
gpg --batch --pinentry-mode loopback --passphrase '' --quick-generate-key 'UO test only <fixture@example.invalid>' ed25519 sign 1d
fingerprint=$(gpg --with-colons --list-keys | awk -F: '$1=="fpr"{print $10;exit}')
gpg --armor --export "$fingerprint" >"$work/test.asc"
# Disposable signature stays outside the upload directory.
mkdir "$work/signed"
cp "$src"/* "$work/signed/"
verify=(python3 scripts/release/verify.py "$work/signed" --key "$work/test.asc" --fingerprint "$fingerprint" --version "$v" --commit "$sha")
reject "${verify[@]}"
bash scripts/release/sign.sh "$work/signed" "$fingerprint"
"${verify[@]}" --stage "$work/install" --target linux-amd64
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
"${verify[@]}" --stage "$work/arm" --target linux-arm64
cmp "$work/arm/infra-agent" "$src/unifiedops-$v-infra-agent-linux-arm64"
"${verify[@]}" --stage "$work/windows" --target windows-amd64
cmp "$work/windows/control-plane.exe" "$src/unifiedops-$v-control-plane-windows-amd64.exe"
reject "${verify[@]}" --fingerprint 0000000000000000000000000000000000000000
reject "${verify[@]}" --commit 0000000000000000000000000000000000000000
reject "${verify[@]}" --version 1.0.0
reject "${verify[@]}" --stage "$work/install" --target linux-amd64
printf 'modified' >>"$work/signed/unifiedops-$v-infra-agent-windows-amd64.exe"
reject "${verify[@]}" --stage "$work/invalid" --target linux-amd64
test ! -e "$work/invalid"
printf 'changed' >>"$work/signed/SHA256SUMS"
reject "${verify[@]}"
echo 'Release verification and negative tests: PASS'
