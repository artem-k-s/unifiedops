#!/usr/bin/env bash
# Explicitly invoked by a signer with an existing GnuPG identity. Never imports private keys.
set -euo pipefail
[[ $# == 2 && $2 =~ ^[A-Fa-f0-9]{40}$ ]] || { echo 'Usage: sign.sh DIRECTORY SIGNING_SUBKEY_FINGERPRINT' >&2; exit 2; }
cd "$1"
[[ ! -e SHA256SUMS.asc && ! -L SHA256SUMS.asc ]] || exit 1
sha256sum --strict --check SHA256SUMS
gpg --armor --digest-algo SHA256 --local-user "$2!" --output SHA256SUMS.asc --detach-sign SHA256SUMS
