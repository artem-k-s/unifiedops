# Use the same OpenSSL workflow as Linux. Git for Windows includes Git Bash.
$ErrorActionPreference = 'Stop'
$git = Get-Command git.exe -ErrorAction Stop
$gitRoot = Split-Path (Split-Path $git.Source -Parent) -Parent
$gitBash = Join-Path $gitRoot 'bin\bash.exe'
if (-not (Test-Path -LiteralPath $gitBash -PathType Leaf)) {
    throw 'Open Git Bash and run bash pki/generate-certs.sh from the repository root.'
}
Push-Location $PSScriptRoot
try {
    & $gitBash ./generate-certs.sh @args
    exit $LASTEXITCODE
} finally {
    Pop-Location
}
