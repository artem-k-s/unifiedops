param([switch]$Browser)

$ErrorActionPreference = 'Stop'

function Invoke-Checked {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program failed with exit code $LASTEXITCODE." }
}

$variables = @(
    'POSTGRES_PASSWORD', 'DATABASE_URL', 'TEST_DATABASE_URL', 'LISTEN_HOST', 'HTTP_PORT', 'GRPC_PORT',
    'ENABLE_OTEL', 'ENABLE_TLS', 'ENABLE_MTLS', 'TLS_CERT_FILE', 'TLS_KEY_FILE', 'TLS_CA_FILE',
    'NODE_EXTRA_CA_CERTS', 'UNIFIEDOPS_BASE_URL', 'UNIFIEDOPS_TEST_PASSWORD', 'UNIFIEDOPS_TEST_LOCAL_CERT'
)
$savedEnvironment = @{}
foreach ($name in $variables) { $savedEnvironment[$name] = [Environment]::GetEnvironmentVariable($name, 'Process') }

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $certFiles = @('ca/ca.pem', 'server/server.pem', 'server/server-key.pem', 'client/client.pem', 'client/client-key.pem', 'client/invalid.pem', 'client/invalid-key.pem')
    $missingCerts = $certFiles | Where-Object { -not (Test-Path -LiteralPath "control-plane-go/testdata/certs/$_") }
    if ($missingCerts) {
        $gitExecutable = (Get-Command git.exe).Source
        $gitBash = Join-Path (Split-Path -Parent (Split-Path -Parent $gitExecutable)) 'bin\bash.exe'
        Push-Location .\control-plane-go\testdata
        try { Invoke-Checked $gitBash @('./generate-test-certs.sh') } finally { Pop-Location }
    }

    $env:TLS_CERT_FILE = (Resolve-Path -LiteralPath 'control-plane-go/testdata/certs/server/server.pem').Path
    $env:TLS_KEY_FILE = (Resolve-Path -LiteralPath 'control-plane-go/testdata/certs/server/server-key.pem').Path
    $env:TLS_CA_FILE = (Resolve-Path -LiteralPath 'control-plane-go/testdata/certs/ca/ca.pem').Path
    $initSql = (Resolve-Path -LiteralPath 'go-deployment/configs/init-db.sql').Path
    $root = (Get-Location).Path
    $serverDirectory = Join-Path $root 'control-plane-go'
    $runID = [guid]::NewGuid().ToString('N')
    $runDirectory = Join-Path $root "tmp\windows-tests-$runID"
    New-Item -ItemType Directory -Path $runDirectory | Out-Null
    $serverBinary = Join-Path $runDirectory 'control-plane.exe'
    $serverLog = Join-Path $runDirectory 'control-plane.log'
    $env:POSTGRES_PASSWORD = [guid]::NewGuid().ToString('N')
    $env:UNIFIEDOPS_TEST_PASSWORD = [guid]::NewGuid().ToString('N')

    $container = Invoke-Checked docker @(
        'run', '--detach', '--rm', '--name', "unifiedops-win-$runID", '--env', 'POSTGRES_USER=aidevops',
        '--env', 'POSTGRES_DB=unifiedops_js', '--env', 'POSTGRES_PASSWORD', '--publish', '127.0.0.1::5432',
        '--mount', "type=bind,source=$initSql,target=/docker-entrypoint-initdb.d/init-db.sql,readonly", 'postgres:15-alpine'
    )
    $binding = Invoke-Checked docker @('port', $container, '5432/tcp')
    if ($binding -notmatch '^127\.0\.0\.1:\d+$') { throw 'Expected a loopback PostgreSQL port.' }
    $env:DATABASE_URL = "postgresql://aidevops:$($env:POSTGRES_PASSWORD)@$binding/unifiedops_js?sslmode=disable"
    $env:TEST_DATABASE_URL = $env:DATABASE_URL

    for ($attempt = 0; $attempt -lt 30; $attempt++) {
        docker exec $container pg_isready -q -h 127.0.0.1 -U aidevops -d unifiedops_js
        if ($LASTEXITCODE -eq 0) { break }
        Start-Sleep -Seconds 1
    }
    if ($LASTEXITCODE -ne 0) { throw 'Test PostgreSQL did not become ready.' }

    Invoke-Checked go @('-C', 'infra-agent-go', 'test', '-short', '-count=1', './...')
    Invoke-Checked go @('-C', 'control-plane-go', 'test', '-p', '1', '-count=1', './...')
    Invoke-Checked go @('-C', 'control-plane-go', 'build', '-buildvcs=false', '-o', $serverBinary, './cmd/server')

    Get-Content -Raw -LiteralPath 'tests/js/integration/fixtures.sql' |
        docker exec -i --env UNIFIEDOPS_TEST_PASSWORD $container psql -X -U aidevops -d unifiedops_js -f -
    if ($LASTEXITCODE -ne 0) { throw 'Could not load the integration fixtures.' }

    $env:LISTEN_HOST = '127.0.0.1'
    $env:HTTP_PORT = '18444'
    $env:GRPC_PORT = '19444'
    $listeners = [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners()
    if ($listeners.Port -contains 18444 -or $listeners.Port -contains 19444) {
        throw 'Ports 18444 and 19444 must be free for the test Control Plane.'
    }
    $env:ENABLE_OTEL = 'false'
    $env:ENABLE_TLS = 'true'
    $env:ENABLE_MTLS = 'true'
    $env:NODE_EXTRA_CA_CERTS = $env:TLS_CA_FILE
    $env:UNIFIEDOPS_BASE_URL = 'https://127.0.0.1:18444'
    $server = Start-Process -FilePath $serverBinary -WorkingDirectory $serverDirectory -WindowStyle Hidden -PassThru `
        -RedirectStandardError $serverLog -RedirectStandardOutput (Join-Path $runDirectory 'stdout.log')

    $serverReady = $false
    for ($attempt = 0; $attempt -lt 15; $attempt++) {
        if ($server.HasExited) { break }
        node -e "fetch(new URL('/health', process.env.UNIFIEDOPS_BASE_URL), { signal: AbortSignal.timeout(1000) }).then(r => { process.exitCode = r.ok ? 0 : 1 }).catch(() => { process.exitCode = 1 })"
        if ($LASTEXITCODE -eq 0) { $serverReady = $true; break }
        Start-Sleep -Seconds 1
    }
    if (-not $serverReady) { throw "Control Plane did not start. Log: $serverLog" }

    Invoke-Checked node @('--test', 'tests/js/smoke/control-plane.test.mjs', 'tests/js/integration/session.test.mjs')
    if ($Browser) {
        $env:UNIFIEDOPS_TEST_LOCAL_CERT = 'true'
        Invoke-Checked npm.cmd @('--prefix', 'tests/js/browser', 'test')
    }
}
finally {
    if ($server -and -not $server.HasExited) {
        Stop-Process -Id $server.Id -ErrorAction SilentlyContinue
        $null = $server.WaitForExit(5000)
    }
    if ($container) { docker stop $container | Out-Null }
    if ($serverBinary -and (Test-Path -LiteralPath $serverBinary)) { Remove-Item -LiteralPath $serverBinary }
    foreach ($name in $variables) { [Environment]::SetEnvironmentVariable($name, $savedEnvironment[$name], 'Process') }
    Pop-Location
}
