param([string]$Endpoint = 'localhost:9444')

$ErrorActionPreference = 'Stop'
$pki = if ($env:UNIFIEDOPS_PKI_DIR) { $env:UNIFIEDOPS_PKI_DIR } else { Join-Path $PSScriptRoot '..\pki' }
$existingKey = $env:AGENT_API_KEY
if (-not $existingKey) {
    $credential = [PSCredential]::new('agent', (Read-Host 'Organization API key' -AsSecureString))
    $env:AGENT_API_KEY = $credential.GetNetworkCredential().Password
    Remove-Variable credential
}
try {
    & go -C $PSScriptRoot run ./cmd/agent -grpc $Endpoint -enable-otel=false -enable-mtls `
        -ca (Join-Path $pki 'ca\ca.pem') -cert (Join-Path $pki 'clients\agent.pem') -key (Join-Path $pki 'clients\agent-key.pem')
    exit $LASTEXITCODE
} finally {
    $env:AGENT_API_KEY = $existingKey
}
