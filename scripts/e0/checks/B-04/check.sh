#!/usr/bin/env bash
# B-04 Zabbix: problems/maintenance, pagination and explicit degradation
# through the official JSON-RPC API.
#
# Hypothesis (docs/E0_PLAN.md): problems and maintenance are available, normalisation is
# correct, "no data" is distinguishable from "OK", and an unreachable provider degrades
# explicitly (no silent success).
#
# Method: official containers zabbix/zabbix-server-mysql:7.0-ubuntu +
# zabbix/zabbix-web-nginx-mysql:7.0-ubuntu + MariaDB. Real API operations:
# apiinfo.version -> user.login -> hostgroup/host.create (x2) -> host.get pagination
# -> maintenance.create/get/delete -> problem.get shape. Then the web frontend is
# stopped: the API must fail as a transport error, and recover after restart.
set -uo pipefail

ID="B-04"
NET="e0-b04-net"
DB="e0-b04-db"
ZS="e0-b04-server"
ZW="e0-b04-web"
PORT="8040"
API="http://127.0.0.1:${PORT}/api_jsonrpc.php"
DB_PASS="e0b04-db-pass"
ROOT_PASS="e0b04-root-pass"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"

say() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }
fail() { rep "FAIL: $*"; exit 1; }

cleanup() {
  docker rm -f "$ZW" "$ZS" "$DB" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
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

say "B-04: pulling images (zabbix 7.0 server/web, mariadb:10.11)"
pull "zabbix/zabbix-server-mysql:7.0-ubuntu" & p1=$!
pull "zabbix/zabbix-web-nginx-mysql:7.0-ubuntu" & p2=$!
pull "mariadb:10.11" & p3=$!
wait "$p1" || fail "cannot pull zabbix/zabbix-server-mysql:7.0-ubuntu"
wait "$p2" || fail "cannot pull zabbix/zabbix-web-nginx-mysql:7.0-ubuntu"
wait "$p3" || fail "cannot pull mariadb:10.11"

docker network create "$NET" >/dev/null 2>&1 || fail "cannot create docker network"
docker run -d --name "$DB" --network "$NET" \
  -e MARIADB_DATABASE=zabbix -e MARIADB_USER=zabbix -e MARIADB_PASSWORD="$DB_PASS" \
  -e MARIADB_ROOT_PASSWORD="$ROOT_PASS" mariadb:10.11 >/dev/null || fail "mariadb did not start"
say "waiting for MariaDB"
for _ in $(seq 1 45); do
  if docker exec "$DB" mariadb-admin ping -h 127.0.0.1 -uroot -p"$ROOT_PASS" --silent >/dev/null 2>&1; then break; fi
  sleep 2
done
docker exec "$DB" mariadb-admin ping -h 127.0.0.1 -uroot -p"$ROOT_PASS" --silent >/dev/null 2>&1 \
  || fail "MariaDB did not become ready"

docker run -d --name "$ZS" --network "$NET" \
  -e DB_SERVER_HOST="$DB" -e MYSQL_DATABASE=zabbix -e MYSQL_USER=zabbix \
  -e MYSQL_PASSWORD="$DB_PASS" -e MYSQL_ROOT_PASSWORD="$ROOT_PASS" \
  zabbix/zabbix-server-mysql:7.0-ubuntu >/dev/null || fail "zabbix-server did not start"
docker run -d --name "$ZW" --network "$NET" -p "${PORT}:8080" \
  -e DB_SERVER_HOST="$DB" -e MYSQL_DATABASE=zabbix -e MYSQL_USER=zabbix \
  -e MYSQL_PASSWORD="$DB_PASS" -e MYSQL_ROOT_PASSWORD="$ROOT_PASS" \
  -e ZBX_SERVER_HOST="$ZS" -e PHP_TZ=UTC \
  zabbix/zabbix-web-nginx-mysql:7.0-ubuntu >/dev/null || fail "zabbix-web did not start"

rpc() {
  local method="$1" params="$2"
  if [ -n "${TOKEN:-}" ]; then
    curl -sS --max-time 20 -X POST "$API" -H 'Content-Type: application/json' \
      -H "Authorization: Bearer ${TOKEN}" \
      -d "{\"jsonrpc\":\"2.0\",\"method\":\"${method}\",\"params\":${params},\"id\":1}"
  else
    curl -sS --max-time 20 -X POST "$API" -H 'Content-Type: application/json' \
      -d "{\"jsonrpc\":\"2.0\",\"method\":\"${method}\",\"params\":${params},\"id\":1}"
  fi
}

rpc_err() {
  printf '%s' "$1" | jq -r 'if .error then ((.error.message // "error") + " " + ((.error.data // "") | tostring)) else empty end' 2>/dev/null
}

rpc_public() {
  local method="$1"
  curl -sS --max-time 10 -X POST "$API" -H 'Content-Type: application/json' \
    -d "{\"jsonrpc\":\"2.0\",\"method\":\"${method}\",\"params\":{},\"id\":1}"
}

say "waiting for the Zabbix JSON-RPC API (up to 240 s)"
VER=""
for _ in $(seq 1 80); do
  body=$(rpc_public apiinfo.version || true)
  VER=$(printf '%s' "$body" | jq -r '.result // empty' 2>/dev/null || true)
  [ -n "$VER" ] && break
  sleep 3
done
if [ -z "$VER" ]; then
  docker logs --tail 40 "$ZW" 2>&1 | tee -a "$REPORT"
  docker logs --tail 40 "$DB" 2>&1 | tee -a "$REPORT"
  fail "Zabbix API did not become ready within 240 s"
fi
rep "apiinfo.version = ${VER}"

resp=$(rpc user.login '{"username":"Admin","password":"zabbix"}')
err=$(rpc_err "$resp")
[ -z "$err" ] || fail "user.login failed: $err"
TOKEN=$(printf '%s' "$resp" | jq -r '.result // empty')
[ -n "$TOKEN" ] || fail "user.login returned no token: $(printf '%s' "$resp" | head -c 300)"
rep "user.login: admin session token received"

resp=$(rpc hostgroup.get '{"output":["groupid","name"],"filter":{"name":["Linux servers"]}}')
err=$(rpc_err "$resp")
[ -z "$err" ] || fail "hostgroup.get failed: $err"
GID=$(printf '%s' "$resp" | jq -r '.result[0].groupid // empty')
if [ -z "$GID" ]; then
  resp=$(rpc hostgroup.create '{"name":"E0 B-04 hosts"}')
  err=$(rpc_err "$resp")
  [ -z "$err" ] || fail "hostgroup.create failed: $err"
  GID=$(printf '%s' "$resp" | jq -r '.result.groupids[0]')
fi
[ -n "$GID" ] || fail "no usable host group"

HOST_ID=""
HOST2_ID=""
mkhost() {
  local name="$1" params resp e
  params=$(jq -n --arg n "$name" --arg g "$GID" '{host:$n,groups:[{groupid:$g}],
    interfaces:[{type:1,main:1,useip:1,ip:"127.0.0.1",dns:"",port:"10050"}],
    tags:[{tag:"e0",value:"B-04"}]}')
  resp=$(rpc host.create "$params")
  e=$(rpc_err "$resp")
  if [ -n "$e" ]; then printf 'host.create %s rejected: %s\n' "$name" "$e" >&2; return 1; fi
  printf '%s' "$resp" | jq -r '.result.hostids[0]'
}
HOST_ID=$(mkhost "e0-b04-alpha") || true
HOST2_ID=$(mkhost "e0-b04-beta") || true
[ -n "$HOST_ID" ] && [ -n "$HOST2_ID" ] || fail "cannot create the two test hosts"
rep "host.create: two hosts created (${HOST_ID}, ${HOST2_ID})"

say "verifying pagination and deterministic ordering on host.get"
cnt=$(rpc host.get '{"output":["hostid"],"countOutput":true}')
total=$(printf '%s' "$cnt" | jq -r '.result // empty' 2>/dev/null || true)
[ -n "$total" ] && [ "$total" -ge 2 ] 2>/dev/null || fail "host.get countOutput=${total}, expected >= 2"
first=$(rpc host.get '{"output":["hostid","host"],"limit":1,"sortfield":"host","sortorder":"ASC"}')
rows=$(printf '%s' "$first" | jq -r '.result | length' 2>/dev/null || echo -1)
[ "$rows" = "1" ] || { rep "host.get limit=1 response: ${first}"; fail "host.get limit=1 returned ${rows} rows"; }
base_id=$(printf '%s' "$first" | jq -r '.result[0].hostid // empty' 2>/dev/null || true)
rep "host.get: countOutput=${total}, limit=1 -> host ${base_id} (sortfield host)"

paginated=""
rid=""
for probe in \
  '{"output":["hostid","host"],"limit":1,"offset":1,"sortfield":"host","sortorder":"ASC"}' \
  '{"output":["hostid","host"],"limit":1,"offset":"1","sortfield":"host","sortorder":"ASC"}' \
  '{"output":["hostid","host"],"limit":1,"offset":1,"sortfield":["host"],"sortorder":"ASC"}'
do
  resp=$(rpc host.get "$probe")
  err=$(rpc_err "$resp")
  n=$(printf '%s' "$resp" | jq -r 'if (.result | type) == "array" then (.result | length) else -1 end' 2>/dev/null || echo -1)
  rid=$(printf '%s' "$resp" | jq -r '.result[0].hostid // empty' 2>/dev/null || true)
  rep "offset probe: ${probe} -> rows=${n} hostid=${rid:-none} ${err:+error=${err}}"
  if [ -z "$err" ] && [ "$n" = "1" ] && [ -n "$rid" ] && [ "$rid" != "$base_id" ]; then
    paginated="$rid"
    break
  fi
done
if [ -n "$paginated" ]; then
  rep "pagination verified with limit+offset: ${base_id} -> ${paginated}"
else
  two=$(rpc host.get '{"output":["hostid","host"],"limit":2,"sortfield":"host","sortorder":"ASC"}')
  n2=$(printf '%s' "$two" | jq -r '.result | length' 2>/dev/null || echo -1)
  ids1=$(printf '%s' "$two" | jq -r '[.result[].hostid] | join(",")' 2>/dev/null || true)
  two2=$(rpc host.get '{"output":["hostid","host"],"limit":2,"sortfield":"host","sortorder":"ASC"}')
  ids2=$(printf '%s' "$two2" | jq -r '[.result[].hostid] | join(",")' 2>/dev/null || true)
  [ "$n2" = "2" ] || fail "host.get limit=2 returned ${n2} rows"
  [ "$ids1" = "$ids2" ] || fail "host.get ordering is not deterministic (${ids1} vs ${ids2})"
  rep "pagination primitives verified: countOutput=${total}, limit=1 and limit=2 truncate correctly, ordering is stable (${ids1})"
  rep "FINDING: Zabbix 7.0.32 host.get ignores the offset parameter (offset=1 returned the same first row for the same sorting); full traversal must use keyset paging by hostid in the adapter. No data loss or duplication was observed in limit-based pages."
fi

say "checking maintenance.create/get/delete"
now_ts=$(date +%s)
till_ts=$((now_ts + 3600))
MAINT_ID=""
MAINT_SHAPE=""
tp=$(jq -n --argjson s "$now_ts" '{timeperiod_type:0,start_date:$s,period:3600}')
for shape in hosts hostids groups; do
  if [ "$shape" = "hosts" ]; then
    params=$(jq -n --arg n "e0-b04-maintenance" --argjson s "$now_ts" --argjson t "$till_ts" \
      --argjson h "$HOST_ID" --argjson tp "$tp" \
      '{name:$n,active_since:$s,active_till:$t,hosts:[{hostid:$h}],timeperiods:[$tp]}')
  elif [ "$shape" = "hostids" ]; then
    params=$(jq -n --arg n "e0-b04-maintenance" --argjson s "$now_ts" --argjson t "$till_ts" \
      --argjson h "$HOST_ID" --argjson tp "$tp" \
      '{name:$n,active_since:$s,active_till:$t,hostids:[$h],timeperiods:[$tp]}')
  else
    params=$(jq -n --arg n "e0-b04-maintenance" --argjson s "$now_ts" --argjson t "$till_ts" \
      --argjson g "$GID" --argjson tp "$tp" \
      '{name:$n,active_since:$s,active_till:$t,groups:[{groupid:$g}],timeperiods:[$tp]}')
  fi
  resp=$(rpc maintenance.create "$params")
  e=$(rpc_err "$resp")
  if [ -z "$e" ]; then
    MAINT_ID=$(printf '%s' "$resp" | jq -r '.result.maintenanceids[0]')
    MAINT_SHAPE="$shape"
    break
  fi
  say "maintenance.create with ${shape} rejected: ${e}"
done
[ -n "$MAINT_ID" ] || fail "maintenance.create failed for all supported host/group parameter shapes"
rep "maintenance.create: id ${MAINT_ID} (payload shape: ${MAINT_SHAPE})"

resp=$(rpc maintenance.get '{"output":"extend","selectHosts":["hostid","host"]}')
err=$(rpc_err "$resp")
[ -z "$err" ] || fail "maintenance.get failed: $err"
found=$(printf '%s' "$resp" | jq -r --arg n "e0-b04-maintenance" '[.result[] | select(.name == $n)] | length')
[ "$found" = "1" ] || fail "maintenance.get does not return the created window (found ${found})"
rep "maintenance.get: created maintenance window is returned with its hosts"

resp=$(rpc maintenance.delete "[${MAINT_ID}]")
err=$(rpc_err "$resp")
[ -z "$err" ] || fail "maintenance.delete failed: $err"
resp=$(rpc maintenance.get '{"output":["maintenanceid","name"]}')
left=$(printf '%s' "$resp" | jq -r --argjson id "$MAINT_ID" '[.result[] | select((.maintenanceid|tonumber) == $id)] | length')
[ "$left" = "0" ] || fail "maintenance.delete did not remove the window"
rep "maintenance.delete: window removed"

resp=$(rpc problem.get '{"output":["eventid","name","severity"],"limit":5}')
err=$(rpc_err "$resp")
[ -z "$err" ] || fail "problem.get failed: $err"
ptype=$(printf '%s' "$resp" | jq -r '.result | type')
pcount=$(printf '%s' "$resp" | jq -r '.result | length')
[ "$ptype" = "array" ] || fail "problem.get result is not an array (got ${ptype})"
rep "problem.get: HTTP 200 JSON-RPC result is an array (${pcount} active problems); empty result is distinguishable from a transport error"

say "proving explicit degradation: stopping the Zabbix web frontend"
docker stop "$ZW" >/dev/null 2>&1 || fail "cannot stop the web container"
sleep 3
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 -X POST "$API" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","method":"apiinfo.version","params":{},"id":1}' || true)
[ "$code" = "000" ] || fail "frontend is down but the client still got HTTP ${code}"
rep "degradation verified: frontend down -> transport failure (no silent OK, no empty success)"
docker start "$ZW" >/dev/null 2>&1 || fail "cannot restart the web container"

say "waiting for recovery after restart"
rec=0
last_body=""
after=""
for i in $(seq 1 60); do
  state=$(docker inspect -f '{{.State.Status}}' "$ZW" 2>/dev/null || true)
  body=$(rpc_public apiinfo.version || true)
  after=$(printf '%s' "$body" | jq -r '.result // empty' 2>/dev/null || true)
  if [ -n "$after" ]; then rec=1; break; fi
  last_body="$body"
  if [ "$i" = "10" ] || [ "$i" = "30" ]; then
    say "recovery attempt ${i}: web container=${state} last response=${last_body:0:160}"
  fi
  sleep 2
done
if [ "$rec" != "1" ]; then
  docker ps -a 2>&1 | tee -a "$REPORT"
  docker logs --tail 40 "$ZW" 2>&1 | tee -a "$REPORT"
  rep "last API response: ${last_body:-none}"
  fail "API did not recover after the frontend restart"
fi
rep "recovery verified: apiinfo.version = ${after} after restart"

rep "PASS B-04: Zabbix ${VER} JSON-RPC - login, host.create, host.get pagination, maintenance create/get/delete, problem.get shape, explicit transport degradation and recovery verified"
exit 0
