#!/usr/bin/env bash
# B-06 NetBox: read-only network/IPAM/DCIM via REST + the official Python client.
#
# Hypothesis (docs/E0_PLAN.md): devices, prefixes and VLANs are readable through the
# official client; pagination works and the client version is compatible with the API.
#
# Method: official container (netboxcommunity/netbox:v4.7.8) + PostgreSQL + Redis.
# Fixtures are created through the REST API (manufacturer -> device type -> role ->
# site -> devices, VLAN, prefix), then read back through the API and through the
# official `pynetbox` client, including limit/offset pagination.
set -uo pipefail

ID="B-06"
PG="e0-b06-pg"
RD="e0-b06-redis"
NB="e0-b06-netbox"
# NetBox 4.7 (netbox-docker 5.1.2) serves the API with granian on port 8080,
# listening on the IPv6 wildcard address.
BASE="http://[::1]:8080"
DB_PASS="e0b06-db-pass"
ADMIN_PASS="e0b06-admin-pass"
SECRET="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
PEPPER="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"

say() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }
fail() { rep "FAIL: $*"; exit 1; }

cleanup() {
  docker rm -f "$NB" "$PG" "$RD" >/dev/null 2>&1 || true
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

say "B-06: pulling images (netbox v4.7.8, postgres:16-alpine, redis:7-alpine)"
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
  docker logs --tail 60 "$PG" 2>&1 | tee -a "$REPORT"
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
  docker logs --tail 60 "$PG" 2>&1 | tee -a "$REPORT"
  docker logs --tail 80 "$NB" 2>&1 | tee -a "$REPORT"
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
# Provision a v1 token through Django's own ORM (v1 is still supported by NetBox 4.7;
# v2 tokens require the "Bearer nbt_<key>.<secret>" header, while v1 uses "Token <secret>"
# and is also accepted by the official pynetbox client).
cat > /tmp/e0b06-token.py <<'PY'
from users.models import Token, User
user = User.objects.get(username="admin")
token = Token(user=user, version=1, description="e0-b06", write_enabled=True)
token.save()
print("TOKEN_V1=" + (token.plaintext or ""))
PY
TOKEN=""
TOKEN_CODE=$(cat /tmp/e0b06-token.py)
for py in python python3; do
  TOKEN=$(docker exec "$NB" "$py" /opt/netbox/netbox/manage.py shell -c "$TOKEN_CODE" 2>/dev/null \
    | sed -n 's/^TOKEN_V1=//p' | tail -1 | tr -d '\r')
  [ -n "$TOKEN" ] && break
done
[ -n "$TOKEN" ] || fail "cannot provision a v1 API token through the NetBox ORM"
AUTH="Token ${TOKEN}"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 -H "Authorization: $AUTH" "${BASE}/api/dcim/devices/")
[ "$code" = "200" ] || fail "token authentication failed (HTTP $code)"
rep "authenticated: REST API read with token (HTTP 200)"

post() {
  local path="$1" body="$2" resp
  resp=$(curl -sS --max-time 20 -w $'\n%{http_code}' -X POST "${BASE}${path}" \
    -H "Authorization: $AUTH" -H 'Content-Type: application/json' -d "$body")
  CODE="${resp##*$'\n'}"
  BODY="${resp%$'\n'*}"
}

say "creating fixtures through the REST API (manufacturer/type/role/site/devices/vlan/prefix)"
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
[ "$CODE" = "201" ] || fail "device-1 create: HTTP $CODE $BODY"
DEV1=$(printf '%s' "$BODY" | jq -r '.id')
post /api/dcim/devices/ "{\"device_type\":${DT},\"role\":${ROLE},\"site\":${SITE},\"name\":\"e0-device-2\",\"status\":\"active\"}"
[ "$CODE" = "201" ] || fail "device-2 create: HTTP $CODE $BODY"
DEV2=$(printf '%s' "$BODY" | jq -r '.id')
post /api/ipam/vlans/ "{\"vid\":110,\"name\":\"e0-vlan-110\",\"site\":${SITE},\"status\":\"active\"}"
[ "$CODE" = "201" ] || fail "vlan create: HTTP $CODE $BODY"
VLAN=$(printf '%s' "$BODY" | jq -r '.id')
post /api/ipam/prefixes/ '{"prefix":"10.86.0.0/24","status":"active","description":"E0 B-06"}'
[ "$CODE" = "201" ] || fail "prefix create: HTTP $CODE $BODY"
PREFIX=$(printf '%s' "$BODY" | jq -r '.id')
rep "fixtures created: devices=${DEV1},${DEV2} vlan=${VLAN} prefix=${PREFIX}"

say "verifying pagination on /api/dcim/devices/"
page1=$(curl -sS --max-time 15 -H "Authorization: $AUTH" "${BASE}/api/dcim/devices/?limit=1")
page2=$(curl -sS --max-time 15 -H "Authorization: $AUTH" "${BASE}/api/dcim/devices/?limit=1&offset=1")
count=$(printf '%s' "$page1" | jq -r '.count')
len1=$(printf '%s' "$page1" | jq -r '.results | length')
next=$(printf '%s' "$page1" | jq -r '.next // empty')
id1=$(printf '%s' "$page1" | jq -r '.results[0].id')
id2=$(printf '%s' "$page2" | jq -r '.results[0].id')
[ "$count" -ge 2 ] || fail "pagination: count=$count, expected >= 2"
[ "$len1" = "1" ] || fail "pagination: limit=1 returned $len1 objects"
[ -n "$next" ] || fail "pagination: next link is empty"
[ "$id1" != "$id2" ] || fail "pagination: offset=1 returned the same device ${id1}"
rep "pagination verified: count=${count}, limit=1 -> id ${id1}, offset=1 -> id ${id2}, next present"

say "reading VLANs and prefixes through the REST API"
vl=$(curl -sS --max-time 15 -H "Authorization: $AUTH" "${BASE}/api/ipam/vlans/?limit=1")
pf=$(curl -sS --max-time 15 -H "Authorization: $AUTH" "${BASE}/api/ipam/prefixes/?limit=1")
vlvid=$(printf '%s' "$vl" | jq -r '.results[0].vid')
vlname=$(printf '%s' "$vl" | jq -r '.results[0].name')
pfcidr=$(printf '%s' "$pf" | jq -r '.results[0].prefix')
[ "$vlvid" = "110" ] || fail "VLAN read failed: vid=$vlvid"
[ "$pfcidr" = "10.86.0.0/24" ] || fail "prefix read failed: $pfcidr"
rep "read verified: vlan ${vlvid} (${vlname}), prefix ${pfcidr}"

say "installing the official client (pynetbox)"
PYBIN="python3"
client_ok=0
if python3 -m pip install --quiet --disable-pip-version-check pynetbox >/dev/null 2>&1; then
  client_ok=1
elif python3 -m pip install --quiet --disable-pip-version-check --break-system-packages pynetbox >/dev/null 2>&1; then
  client_ok=1
elif python3 -m venv /tmp/e0pynb >/dev/null 2>&1 && /tmp/e0pynb/bin/pip install --quiet pynetbox >/dev/null 2>&1; then
  PYBIN="/tmp/e0pynb/bin/python3"
  client_ok=1
fi
[ "$client_ok" = "1" ] || fail "cannot install the official NetBox client (pynetbox)"

TOKEN="$TOKEN" BASE="$BASE" "$PYBIN" - <<'PY' | tee -a "$REPORT"
import os
import pynetbox

nb = pynetbox.api(os.environ["BASE"], token=os.environ["TOKEN"])
devices = sorted(d.name for d in nb.dcim.devices.all())
prefixes = sorted(str(p.prefix) for p in nb.ipam.prefixes.all())
vlans = sorted(v.vid for v in nb.ipam.vlans.all())
counts = (nb.dcim.devices.count(), nb.ipam.prefixes.count(), nb.ipam.vlans.count())
print("pynetbox", pynetbox.__version__, "devices:", devices, "prefixes:", prefixes, "vlans:", vlans, "counts:", counts)
assert devices == ["e0-device-1", "e0-device-2"], devices
assert "10.86.0.0/24" in prefixes, prefixes
assert 110 in vlans, vlans
assert counts == (2, 1, 1), "unexpected object counts through the official client: %r" % (counts,)
print("OFFICIAL_CLIENT_OK")
PY
[ "${PIPESTATUS[0]}" = "0" ] || fail "official client scenario failed"

ver=$(curl -sS --max-time 10 "${BASE}/api/status/" | jq -r '."netbox-version" // empty')
apiver=$(curl -sS -D - -o /dev/null --max-time 10 "${BASE}/api/status/" | tr -d '\r' | sed -n 's/^[Aa][Pp][Ii]-[Vv]ersion: //p')
rep "server: NetBox ${ver:-unknown}, API-Version ${apiver:-unknown}"

rep "PASS B-06: devices/prefixes/VLANs read through REST and the official pynetbox client; limit/offset pagination verified; client-server versions compatible"
exit 0
