#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

if [[ $# -gt 1 || ( $# -eq 1 && $1 != --check ) ]]; then
  printf 'Usage: %s [--check]\n' "$0" >&2
  exit 2
fi

generated=$(mktemp -d)
trap 'rm -rf -- "$generated"' EXIT

protoc --proto_path=control-plane-go \
  --go_out="$generated" --go_opt=paths=source_relative \
  --go-grpc_out="$generated" --go-grpc_opt=paths=source_relative \
  api/proto/agent.proto

for destination in control-plane-go/api/proto infra-agent-go/pkg/proto; do
  for file in agent.pb.go agent_grpc.pb.go; do
    if [[ ${1:-} == --check ]]; then
      if ! cmp -s "$generated/api/proto/$file" "$destination/$file"; then
        printf 'Generated protobuf differs: %s/%s. Run make proto.\n' "$destination" "$file" >&2
        exit 1
      fi
    else
      cp "$generated/api/proto/$file" "$destination/$file"
    fi
  done
done
