#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
protoc --proto_path=control-plane-go \
  --go_out=control-plane-go --go_opt=paths=source_relative \
  --go-grpc_out=control-plane-go --go-grpc_opt=paths=source_relative \
  api/proto/agent.proto
cp control-plane-go/api/proto/agent{,_grpc}.pb.go infra-agent-go/pkg/proto/
