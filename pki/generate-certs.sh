#!/usr/bin/env bash
set -euo pipefail
umask 077
# Git Bash otherwise treats OpenSSL's /CN=... arguments as Windows paths.
export MSYS2_ARG_CONV_EXCL='/CN='
pki_dir=${UNIFIEDOPS_PKI_DIR:-$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)}
server_san=DNS:localhost,IP:127.0.0.1
client_name=agent

if [[ ${1:-} == --client ]]; then
    [[ $# == 2 ]] || { echo "Usage: $0 --client NAME" >&2; exit 2; }
    client_name=$2
elif (( $# > 1 )); then
    echo "Usage: $0 [DNS:name,IP:address] or $0 --client NAME" >&2
    exit 2
elif (( $# == 1 )); then
    server_san=$1
fi
[[ "$client_name" =~ ^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$ ]] || {
    echo 'Invalid client name.' >&2; exit 2;
}
[[ "$server_san" =~ ^(DNS:[a-zA-Z0-9.-]+|IP:[0-9a-fA-F:.]+)(,(DNS:[a-zA-Z0-9.-]+|IP:[0-9a-fA-F:.]+))*$ ]] || {
    echo 'Use comma-separated DNS:name or IP:address entries for the server certificate.' >&2; exit 2;
}
command -v openssl >/dev/null || { echo 'OpenSSL 1.1.1 or later is required.' >&2; exit 1; }

mkdir -p "$pki_dir"
lock="$pki_dir/.generation-lock"
mkdir "$lock" || { echo "PKI generation lock already exists: $lock" >&2; exit 1; }
trap 'rm -rf -- "$lock"' EXIT

require_new() {
    local path
    for path in "$@"; do
        if [[ -e "$path" || -L "$path" ]]; then
            echo "Keeping existing PKI file: $path" >&2
            exit 1
        fi
    done
}

issue_cert() {
    local stem=$1 subject=$2 usage=$3 sans=${4:-}
    local ext="$lock/$stem.ext"
    {
        printf 'basicConstraints=critical,CA:FALSE\n'
        printf 'keyUsage=critical,digitalSignature,keyEncipherment\n'
        printf 'extendedKeyUsage=%s\n' "$usage"
        if [[ -n "$sans" ]]; then printf 'subjectAltName=%s\n' "$sans"; fi
    } > "$ext"
    openssl req -new -newkey rsa:2048 -nodes -subj "/CN=$subject/O=UnifiedOps" \
        -keyout "$lock/$stem-key.pem" -out "$lock/$stem.csr"
    openssl x509 -req -in "$lock/$stem.csr" -CA "$ca_cert" -CAkey "$ca_key" \
        -set_serial "0x$(openssl rand -hex 16)" -days 365 -sha256 -extfile "$ext" \
        -out "$lock/$stem.pem"
}

mkdir -p "$pki_dir/clients"
require_new "$pki_dir/clients/$client_name.pem" "$pki_dir/clients/$client_name-key.pem"
if [[ ${1:-} == --client ]]; then
    ca_cert="$pki_dir/ca/ca.pem"
    ca_key="$pki_dir/ca/ca-key.pem"
    [[ -s "$ca_cert" && -s "$ca_key" ]] || {
        echo 'The installation CA certificate and signing key are required.' >&2; exit 1;
    }
else
    require_new "$pki_dir/ca/ca.pem" "$pki_dir/ca/ca-key.pem" \
        "$pki_dir/server/server.pem" "$pki_dir/server/server-key.pem"
    ca_cert="$lock/ca.pem"
    ca_key="$lock/ca-key.pem"
    openssl req -x509 -newkey rsa:3072 -nodes -sha256 -days 3650 \
        -subj '/CN=UnifiedOps Installation CA/O=UnifiedOps' \
        -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign,cRLSign' \
        -keyout "$ca_key" -out "$ca_cert"
    issue_cert server 'UnifiedOps Control Plane' serverAuth "$server_san"
fi

issue_cert "$client_name" "$client_name" clientAuth
if [[ ${1:-} != --client ]]; then
    mkdir -p "$pki_dir/ca" "$pki_dir/server"
    mv "$ca_cert" "$ca_key" "$pki_dir/ca/"
    mv "$lock/server.pem" "$lock/server-key.pem" "$pki_dir/server/"
fi
mv "$lock/$client_name.pem" "$lock/$client_name-key.pem" "$pki_dir/clients/"
printf 'UnifiedOps PKI: %s\n' "$pki_dir"
