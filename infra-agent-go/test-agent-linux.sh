#!/usr/bin/env bash
set -euo pipefail

agent_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
pki_dir=${UNIFIEDOPS_PKI_DIR:-"$agent_dir/../pki"}
if [[ -z "${AGENT_API_KEY:-}" ]]; then
    read -rs -p 'Organization API key: ' AGENT_API_KEY
    printf '\n'
fi
export AGENT_API_KEY
cd "$agent_dir"
exec go run ./cmd/agent -grpc "${1:-localhost:9444}" -enable-otel=false -enable-mtls \
    -ca "$pki_dir/ca/ca.pem" -cert "$pki_dir/clients/agent.pem" -key "$pki_dir/clients/agent-key.pem"
