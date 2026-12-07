@echo off
setlocal
if not defined DATABASE_URL (
    echo Set DATABASE_URL for UnifiedOps Control Plane. See ..\go-deployment\README.md.
    exit /b 1
)
if not defined ENABLE_TLS set ENABLE_TLS=true
if not defined ENABLE_MTLS set ENABLE_MTLS=true
if not defined PRODUCTION set PRODUCTION=true
if not defined TLS_CA_FILE set "TLS_CA_FILE=%~dp0..\pki\ca\ca.pem"
if not defined TLS_CERT_FILE set "TLS_CERT_FILE=%~dp0..\pki\server\server.pem"
if not defined TLS_KEY_FILE set "TLS_KEY_FILE=%~dp0..\pki\server\server-key.pem"
if not defined HTTP_PORT set HTTP_PORT=8444
if not defined GRPC_PORT set GRPC_PORT=9444
if not defined ENABLE_OTEL set ENABLE_OTEL=false

set "BINARY=%~dp0..\bin\control-plane.exe"
if not exist "%BINARY%" set "BINARY=%~dp0bin\control-plane.exe"
if not exist "%BINARY%" (
    echo Build the control-plane binary before starting UnifiedOps.
    exit /b 1
)
pushd "%~dp0"
"%BINARY%"
set RESULT=%ERRORLEVEL%
popd
exit /b %RESULT%
