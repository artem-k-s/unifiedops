#!/bin/bash
# Generate Go code from Protocol Buffers

echo "Generating Go code from Protocol Buffers..."

# Install protoc-gen-go if not installed
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Generate Go code
protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    api/proto/agent.proto

echo "✅ Protocol Buffers generated!"
echo "Generated files:"
echo "  - api/proto/agent.pb.go"
echo "  - api/proto/agent_grpc.pb.go"
