# Generate Go code from Protocol Buffers (Windows)

Write-Host "Generating Go code from Protocol Buffers..." -ForegroundColor Green

# Install protoc-gen-go if not installed
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Generate Go code
protoc --go_out=. --go_opt=paths=source_relative `
    --go-grpc_out=. --go-grpc_opt=paths=source_relative `
    api/proto/agent.proto

Write-Host "✅ Protocol Buffers generated!" -ForegroundColor Green
Write-Host "Generated files:"
Write-Host "  - api/proto/agent.pb.go"
Write-Host "  - api/proto/agent_grpc.pb.go"
