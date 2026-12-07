#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 5 ]]; then
    echo "Usage: sudo bash $0 BINARY HOST:PORT CA_CERT CLIENT_CERT CLIENT_KEY" >&2
    exit 2
fi
if (( EUID != 0 )); then
    echo 'Run the UnifiedOps agent installer as root.' >&2
    exit 1
fi

binary=$1
endpoint=$2
ca=$3
certificate=$4
private_key=$5
unit_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/systemd" && pwd)
endpoint_pattern='^([a-zA-Z0-9._-]+|\[[0-9a-fA-F:]+\]):([0-9]{1,5})$'
if ! [[ "$endpoint" =~ $endpoint_pattern ]] || (( 10#${BASH_REMATCH[2]} < 1 || 10#${BASH_REMATCH[2]} > 65535 )); then
    echo 'Use HOST:PORT, or [IPv6]:PORT, for the Control Plane gRPC endpoint.' >&2
    exit 2
fi
for file in "$binary" "$ca" "$certificate" "$private_key"; do
    [[ -s "$file" ]] || { printf 'Missing or empty file: %s\n' "$file" >&2; exit 1; }
done
command -v systemctl >/dev/null
command -v openssl >/dev/null
openssl verify -purpose sslclient -CAfile "$ca" "$certificate"
cert_public_key=$(openssl x509 -in "$certificate" -pubkey -noout)
private_public_key=$(openssl pkey -in "$private_key" -passin pass: -pubout)
if [[ "$cert_public_key" != "$private_public_key" ]]; then
    echo 'Client certificate and private key do not match.' >&2
    exit 1
fi
read -rs -p 'Organization API key: ' api_key
printf '\n'
if ! [[ "$api_key" =~ ^[[:alnum:]_-]+={0,2}$ ]]; then
    echo 'Enter an organization API key issued by UnifiedOps.' >&2
    exit 2
fi

install -d -m 0755 /opt/infra-agent
install -d -m 0700 /etc/unifiedops-agent
install -m 0755 "$binary" /opt/infra-agent/infra-agent-linux
install -m 0644 "$ca" /etc/unifiedops-agent/ca.pem
install -m 0644 "$certificate" /etc/unifiedops-agent/client.pem
install -m 0600 "$private_key" /etc/unifiedops-agent/client-key.pem
umask 077
env_file=$(mktemp /etc/unifiedops-agent/.agent.env.XXXXXX)
trap 'rm -f -- "$env_file"' EXIT
printf 'AGENT_API_KEY=%s\nCONTROL_PLANE_GRPC=%s\n' "$api_key" "$endpoint" > "$env_file"
mv -f -- "$env_file" /etc/unifiedops-agent/agent.env
unset api_key
install -m 0644 "$unit_dir/infra-agent.service" /etc/systemd/system/infra-agent.service
systemctl daemon-reload
systemctl enable infra-agent.service
systemctl restart infra-agent.service
systemctl status --no-pager infra-agent.service
