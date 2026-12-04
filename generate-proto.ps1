$ErrorActionPreference = 'Stop'

Push-Location $PSScriptRoot
try {
    protoc --proto_path=control-plane-go `
        --go_out=control-plane-go --go_opt=paths=source_relative `
        --go-grpc_out=control-plane-go --go-grpc_opt=paths=source_relative `
        api/proto/agent.proto
    if ($LASTEXITCODE -ne 0) { throw 'Protocol Buffers generation failed.' }
    Copy-Item -Path 'control-plane-go/api/proto/agent.pb.go', 'control-plane-go/api/proto/agent_grpc.pb.go' `
        -Destination 'infra-agent-go/pkg/proto/'
}
finally {
    Pop-Location
}
