#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
repo=$PWD
if [[ ! -x bin/control-plane ]]; then
    printf '%s\n' 'Build bin/control-plane with make build first.' >&2
    exit 1
fi
certs="$repo/control-plane-go/testdata/certs"
if [[ ! -r "$certs/server/server.pem" || ! -r "$certs/server/server-key.pem" || ! -r "$certs/ca/ca.pem" ]]; then
    printf '%s\n' 'Generate the Control Plane test certificates first.' >&2
    exit 1
fi
umask 077
scratch=$(mktemp -d)
container= server=
cleanup() {
    if [[ -n "$server" ]]; then
        kill "$server" 2>/dev/null || true
        wait "$server" 2>/dev/null || true
    fi
    if [[ -n "$container" ]]; then
        docker stop "$container" >/dev/null 2>&1 || true
    fi
    rm -rf "$scratch"
}
trap cleanup EXIT
export POSTGRES_PASSWORD UNIFIEDOPS_TEST_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
UNIFIEDOPS_TEST_PASSWORD=$(openssl rand -hex 24)
container=$(docker run -d --rm -e POSTGRES_USER=aidevops -e POSTGRES_DB=unifiedops_js \
    -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:15-alpine)
postgres() {
    docker exec -i -e UNIFIEDOPS_TEST_PASSWORD "$container" \
        psql -X -v ON_ERROR_STOP=1 -U aidevops -d unifiedops_js "$@"
}
for ((attempt=0; attempt<30; attempt++)); do
    if docker exec "$container" pg_isready -q -h 127.0.0.1 -U aidevops -d unifiedops_js; then
        break
    fi
    sleep 1
done
postgres < go-deployment/configs/init-db.sql >/dev/null
postgres < tests/js/integration/fixtures.sql >/dev/null
postgres < tests/performance/catalog-fleet.sql

binding=$(docker port "$container" 5432/tcp)
[[ "$binding" =~ ^127\.0\.0\.1:[0-9]+$ ]]
export DATABASE_URL="postgresql://aidevops:$POSTGRES_PASSWORD@$binding/unifiedops_js?sslmode=disable"
unset POSTGRES_PASSWORD
export LISTEN_HOST=127.0.0.1 HTTP_PORT="${UNIFIEDOPS_FLEET_HTTP_PORT:-28544}" GRPC_PORT="${UNIFIEDOPS_FLEET_GRPC_PORT:-29544}"
export ENABLE_TLS=true ENABLE_MTLS=true ENABLE_OTEL=false PRODUCTION=true
export TLS_CA_FILE="$certs/ca/ca.pem" TLS_CERT_FILE="$certs/server/server.pem" TLS_KEY_FILE="$certs/server/server-key.pem"
export UNIFIEDOPS_BASE_URL="https://$LISTEN_HOST:$HTTP_PORT" NODE_EXTRA_CA_CERTS="$TLS_CA_FILE"
(
    cd control-plane-go
    exec ../bin/control-plane
) > "$scratch/control-plane.log" 2>&1 &
server=$!
for ((attempt=0; attempt<15; attempt++)); do
    if ! kill -0 "$server"; then
        cat "$scratch/control-plane.log" >&2
        exit 1
    fi
    if curl --noproxy '*' -fsS --max-time 1 --cacert "$TLS_CA_FILE" "$UNIFIEDOPS_BASE_URL/health" >/dev/null 2>&1; then
        break
    fi
    sleep 1
done
curl --noproxy '*' -fsS --max-time 2 --cacert "$TLS_CA_FILE" "$UNIFIEDOPS_BASE_URL/health" >/dev/null
node tests/performance/catalog-fleet.mjs
