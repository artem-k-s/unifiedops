#!/usr/bin/env bash
# B-02 SDK generation from a real OpenAPI document.
#
# Hypothesis (docs/E0_PLAN.md): for a product with OpenAPI, a client is generated from
# the published specification, covers the contract operation set, replaces hand-written
# code and produces typed errors. This check takes the OpenAPI 3 document that NetBox
# serves at /api/schema/, generates a Go client with oapi-codegen in an autonomous Go
# module (scripts/e0/checks/B-02/gomod) and performs real read operations against the
# running NetBox container through that generated client.
set -uo pipefail

ID="B-02"
PG="e0-b02-pg"
RD="e0-b02-redis"
NB="e0-b02-netbox"
# NetBox 4.7 (netbox-docker 5.1.2) serves the API with granian on port 8080,
# listening on the IPv6 wildcard address.
BASE="http://[::1]:8080"
DB_PASS="e0b02-db-pass"
ADMIN_PASS="e0b02-admin-pass"
SECRET="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
PEPPER="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
WORK="/tmp/e0b02"
SCHEMA="$WORK/netbox-openapi.yaml"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"

say() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }
fail() { rep "FAIL: $*"; exit 1; }

cleanup() {
  docker rm -f "$NB" "$PG" "$RD" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

pull() {
  local img="$1"
  for _ in 1 2 3; do
    docker pull "$img" >/dev/null 2>&1 && return 0
    sleep 5
  done
  return 1
}

say "B-02: pulling images (netbox v4.7.8, postgres:16-alpine, redis:7-alpine)"
pull "netboxcommunity/netbox:v4.7.8" & p1=$!
pull "postgres:16-alpine" & p2=$!
pull "redis:7-alpine" & p3=$!
wait "$p1" || fail "cannot pull netboxcommunity/netbox:v4.7.8"
wait "$p2" || fail "cannot pull postgres:16-alpine"
wait "$p3" || fail "cannot pull redis:7-alpine"

docker run -d --name "$PG" --network host \
  -e POSTGRES_DB=netbox -e POSTGRES_USER=netbox -e POSTGRES_PASSWORD="$DB_PASS" \
  postgres:16-alpine >/dev/null || fail "postgres did not start"
say "waiting for PostgreSQL"
pg_ready=0
for _ in $(seq 1 60); do
  if docker exec "$PG" pg_isready -U netbox -d netbox >/dev/null 2>&1; then pg_ready=1; break; fi
  sleep 2
done
if [ "$pg_ready" != "1" ]; then
  docker ps -a 2>&1 | tee -a "$REPORT"
  docker logs --tail 40 "$PG" 2>&1 | tee -a "$REPORT"
  fail "PostgreSQL did not become ready"
fi
docker run -d --name "$RD" --network host redis:7-alpine >/dev/null || fail "redis did not start"
docker run -d --name "$NB" --network host \
  -e DB_HOST=127.0.0.1 -e DB_NAME=netbox -e DB_USER=netbox -e DB_PASSWORD="$DB_PASS" \
  -e REDIS_HOST=127.0.0.1 -e REDIS_PORT=6379 -e REDIS_DATABASE=0 \
  -e REDIS_CACHE_HOST=127.0.0.1 -e REDIS_CACHE_PORT=6379 -e REDIS_CACHE_DATABASE=1 \
  -e MAX_DB_WAIT_TIME=420 -e REDIS_WAIT_TIMEOUT=120 \
  -e SECRET_KEY="$SECRET" -e API_TOKEN_PEPPER_1="$PEPPER" \
  -e ALLOWED_HOSTS='*' -e SKIP_SUPERUSER=true \
  netboxcommunity/netbox:v4.7.8 >/dev/null || fail "netbox did not start"

say "waiting for the NetBox REST API (up to 420 s)"
ready=0
for _ in $(seq 1 140); do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE}/api/" || true)
  case "$code" in
    200|301|302|403) ready=1; break ;;
  esac
  sleep 3
done
if [ "$ready" != "1" ]; then
  docker ps -a 2>&1 | tee -a "$REPORT"
  docker logs --tail 60 "$NB" 2>&1 | tee -a "$REPORT"
  fail "NetBox API did not become ready within 420 s"
fi

say "provisioning an admin account and an API token"
mk_admin() {
  docker exec -e DJANGO_SUPERUSER_PASSWORD="$ADMIN_PASS" "$NB" \
    python /opt/netbox/netbox/manage.py createsuperuser --noinput \
    --username admin --email admin@example.com >/dev/null 2>&1 && return 0
  docker exec -e DJANGO_SUPERUSER_PASSWORD="$ADMIN_PASS" "$NB" \
    python3 /opt/netbox/netbox/manage.py createsuperuser --noinput \
    --username admin --email admin@example.com >/dev/null 2>&1 && return 0
  return 1
}
mk_admin || say "admin already exists"
# Provision a v1 token through Django's own ORM (v1 is still supported by NetBox 4.7 and
# gives a single simple contract for REST and for the generated client probe).
cat > /tmp/e0b02-token.py <<'PY'
from users.models import Token, User
user = User.objects.get(username="admin")
token = Token(user=user, version=1, description="e0-b02", write_enabled=True)
token.save()
print("TOKEN_V1=" + (token.plaintext or ""))
PY
TOKEN=""
TOKEN_CODE=$(cat /tmp/e0b02-token.py)
for py in python python3; do
  TOKEN=$(docker exec "$NB" "$py" /opt/netbox/netbox/manage.py shell -c "$TOKEN_CODE" 2>/dev/null \
    | sed -n 's/^TOKEN_V1=//p' | tail -1 | tr -d '\r')
  [ -n "$TOKEN" ] && break
done
[ -n "$TOKEN" ] || fail "cannot provision a v1 API token through the NetBox ORM"
AUTH="Token ${TOKEN}"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 -H "Authorization: $AUTH" "${BASE}/api/dcim/devices/")
[ "$code" = "200" ] || fail "token authentication failed (HTTP $code)"

post() {
  local path="$1" body="$2" resp
  resp=$(curl -sS --max-time 20 -w $'\n%{http_code}' -X POST "${BASE}${path}" \
    -H "Authorization: $AUTH" -H 'Content-Type: application/json' -d "$body")
  CODE="${resp##*$'\n'}"
  BODY="${resp%$'\n'*}"
}

say "creating fixtures so that the contract probe reads real objects"
post /api/dcim/manufacturers/ '{"name":"E0 Vendor","slug":"e0-vendor"}'
[ "$CODE" = "201" ] || fail "manufacturer create: HTTP $CODE $BODY"
MAN=$(printf '%s' "$BODY" | jq -r '.id')
post /api/dcim/device-types/ "{\"manufacturer\":${MAN},\"model\":\"E0 Model\",\"slug\":\"e0-model\"}"
[ "$CODE" = "201" ] || fail "device-type create: HTTP $CODE $BODY"
DT=$(printf '%s' "$BODY" | jq -r '.id')
post /api/dcim/device-roles/ '{"name":"E0 Role","slug":"e0-role"}'
[ "$CODE" = "201" ] || fail "device-role create: HTTP $CODE $BODY"
ROLE=$(printf '%s' "$BODY" | jq -r '.id')
post /api/dcim/sites/ '{"name":"E0 Site","slug":"e0-site"}'
[ "$CODE" = "201" ] || fail "site create: HTTP $CODE $BODY"
SITE=$(printf '%s' "$BODY" | jq -r '.id')
post /api/dcim/devices/ "{\"device_type\":${DT},\"role\":${ROLE},\"site\":${SITE},\"name\":\"e0-device-1\",\"status\":\"active\"}"
[ "$CODE" = "201" ] || fail "device create: HTTP $CODE $BODY"
post /api/ipam/vlans/ "{\"vid\":110,\"name\":\"e0-vlan-110\",\"site\":${SITE},\"status\":\"active\"}"
[ "$CODE" = "201" ] || fail "vlan create: HTTP $CODE $BODY"
post /api/ipam/prefixes/ '{"prefix":"10.86.0.0/24","status":"active","description":"E0 B-02"}'
[ "$CODE" = "201" ] || fail "prefix create: HTTP $CODE $BODY"
rep "fixtures created through REST (site/device/vlan/prefix)"

say "downloading the machine-readable OpenAPI document"
mkdir -p "$WORK"
curl -sS --max-time 60 -H "Authorization: $AUTH" -H 'Accept: application/yaml' \
  "${BASE}/api/schema/" -o "$SCHEMA" || fail "cannot download /api/schema/"
[ -s "$SCHEMA" ] || fail "OpenAPI document is empty"
schema_size=$(wc -c < "$SCHEMA")
if ! grep -qE '^[[:space:]]*"?openapi"?[[:space:]]*:' "$SCHEMA"; then
  say "the first schema response did not look like OpenAPI; retrying with ?format=openapi"
  curl -sS --max-time 60 -H "Authorization: $AUTH" \
    "${BASE}/api/schema/?format=openapi" -o "$SCHEMA" || fail "cannot download /api/schema/?format=openapi"
  [ -s "$SCHEMA" ] || fail "OpenAPI document is empty (format=openapi)"
  schema_size=$(wc -c < "$SCHEMA")
fi
grep -qE '^[[:space:]]*"?openapi"?[[:space:]]*:' "$SCHEMA" || fail "the downloaded document is not an OpenAPI document"
head -c 200 "$SCHEMA" | tr -d '\r' | head -5 | tee -a "$REPORT"
schema_version=$(grep -m1 -E '^[[:space:]]*"?openapi"?[[:space:]]*:' "$SCHEMA" | sed -e 's/^[[:space:]]*//' -e 's/^"//' -e 's/".*$//' -e 's/^openapi:[[:space:]]*//' | tr -d '\r')
path_count=$(grep -cE '^  /api/' "$SCHEMA" || true)
if [ "${path_count:-0}" -lt 10 ]; then
  path_count=$(grep -oE '"/api/[^"]+"' "$SCHEMA" | sort -u | wc -l | tr -d ' ')
fi
rep "OpenAPI document: ${schema_size} bytes, openapi=${schema_version:-unknown}, API paths=${path_count}"
[ "${path_count:-0}" -ge 10 ] || fail "OpenAPI document has only ${path_count} API paths"

say "generating a Go client with oapi-codegen (autonomous module in the check directory)"
command -v go >/dev/null 2>&1 || fail "Go toolchain is not available on the runner"
rep "go version: $(go version)"
export GOBIN="$WORK/bin"
mkdir -p "$WORK/bin" "$WORK/gomod/generated"
cp -a scripts/e0/checks/B-02/gomod/. "$WORK/gomod/"
export GOFLAGS="-mod=mod"
GEN_VERSION=""
for gen_candidate in v2.9.0 v2.7.2; do
  say "trying oapi-codegen ${gen_candidate}"
  if ! go install "github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@${gen_candidate}" >/dev/null 2>&1; then
    say "cannot install oapi-codegen ${gen_candidate}; trying the next version"
    continue
  fi
  oapi_version=$("$WORK/bin/oapi-codegen" --version | head -1)
  rep "generator: ${oapi_version}"
  if ! "$WORK/bin/oapi-codegen" -generate types,client -package generated \
      -o "$WORK/gomod/generated/client.gen.go" "$SCHEMA" 2> "$WORK/gen.err"; then
    say "oapi-codegen ${gen_candidate} rejected the NetBox document: $(tail -2 "$WORK/gen.err")"
    continue
  fi
  if ( cd "$WORK/gomod" && go mod tidy >/dev/null 2>&1 && go build -o "$WORK/bin/b02probe" . 2> "$WORK/build.err" ); then
    GEN_VERSION="$gen_candidate"
    break
  fi
  say "generated code from ${gen_candidate} does not compile: $(tail -3 "$WORK/build.err")"
done
[ -n "$GEN_VERSION" ] || fail "no supported oapi-codegen version produced a compilable client from the NetBox OpenAPI document"
rep "generator version accepted: ${GEN_VERSION}"
generated_size=$(wc -c < "$WORK/gomod/generated/client.gen.go")
generated_ops=$(grep -cE '^func \(c \*Client\) [A-Za-z0-9]+\(' "$WORK/gomod/generated/client.gen.go" || true)
rep "generated client: ${generated_size} bytes, ${generated_ops} client operations, typed models included"
[ "${generated_ops:-0}" -ge 50 ] || fail "generated client exposes only ${generated_ops} operations"

say "compiling the generated client and running the contract probe"
NETBOX_BASE="$BASE" NETBOX_TOKEN="$TOKEN" "$WORK/bin/b02probe" > "$WORK/probe.log" 2>&1
probe_rc=$?
cat "$WORK/probe.log" | tee -a "$REPORT"
[ "$probe_rc" = "0" ] || fail "generated client contract probe failed (rc=${probe_rc})"

rep "PASS B-02: OpenAPI document from NetBox (${schema_version:-unknown}, ${path_count} paths) -> oapi-codegen client (${generated_ops} operations) compiled in an autonomous Go module and executed 3 read operations against the NetBox container (devices, prefixes, VLANs) with typed list contract checks"
exit 0
