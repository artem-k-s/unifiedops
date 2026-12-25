#!/usr/bin/env bash
# B-05 GLPI: incident ticket + asset link through the official REST API.
#
# Hypothesis (docs/E0_PLAN.md): a ticket is created, the link to an ITAM asset is
# persisted, and the ITIL fields are sufficient for the Service Desk scenario.
# Idempotency is a UnifiedOps core concern (canonical identifier + provider_ref);
# this check measures the provider-side capability and records the scope explicitly.
#
# Method: official containers glpi/glpi:10.0.28 + MariaDB. Real operations:
# auto-install, API enablement, app token, initSession, Computer create, duplicate
# asset probe, Ticket create with ITIL fields, Item_Ticket link, read-back.
set -uo pipefail

ID="B-05"
NET="e0-b05-net"
DB="e0-b05-db"
GLPI="e0-b05-glpi"
PORT="8085"
BASE="http://127.0.0.1:${PORT}"
DB_PASS="e0b05-db-pass"
ROOT_PASS="e0b05-root-pass"
APP_TOKEN="a1b2c3d4e5f60718293a4b5c6d7e8f90"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"

say() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }
fail() { rep "FAIL: $*"; exit 1; }

cleanup() {
  docker rm -f "$GLPI" "$DB" >/dev/null 2>&1 || true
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

say "B-05: pulling images (glpi/glpi:10.0.28, mariadb:10.11)"
pull "glpi/glpi:10.0.28" & p1=$!
pull "mariadb:10.11" & p2=$!
wait "$p1" || fail "cannot pull glpi/glpi:10.0.28"
wait "$p2" || fail "cannot pull mariadb:10.11"

docker network create "$NET" >/dev/null 2>&1 || fail "cannot create docker network"
docker run -d --name "$DB" --network "$NET" \
  -e MARIADB_DATABASE=glpi -e MARIADB_USER=glpi -e MARIADB_PASSWORD="$DB_PASS" \
  -e MARIADB_ROOT_PASSWORD="$ROOT_PASS" mariadb:10.11 >/dev/null || fail "mariadb did not start"
say "waiting for MariaDB"
for _ in $(seq 1 45); do
  if docker exec "$DB" mariadb-admin ping -h 127.0.0.1 -uroot -p"$ROOT_PASS" --silent >/dev/null 2>&1; then break; fi
  sleep 2
done
docker exec "$DB" mariadb-admin ping -h 127.0.0.1 -uroot -p"$ROOT_PASS" --silent >/dev/null 2>&1 \
  || fail "MariaDB did not become ready"

docker run -d --name "$GLPI" --network "$NET" -p "${PORT}:80" \
  -e GLPI_DB_HOST="$DB" -e GLPI_DB_PORT=3306 -e GLPI_DB_NAME=glpi \
  -e GLPI_DB_USER=glpi -e GLPI_DB_PASSWORD="$DB_PASS" \
  -e GLPI_CRONTAB_ENABLED=0 \
  glpi/glpi:10.0.28 >/dev/null || fail "glpi did not start"

dbq() {
  docker exec "$DB" mariadb -N -uglpi -p"$DB_PASS" glpi -e "$1" 2>/dev/null
}

say "waiting for the GLPI auto-install (up to 240 s)"
tables=0
for _ in $(seq 1 80); do
  tables=$(dbq "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='glpi'" || echo 0)
  case "$tables" in ''|*[!0-9]*) tables=0 ;; esac
  [ "$tables" -gt 60 ] && break
  sleep 3
done
if [ "$tables" -le 60 ]; then
  say "auto-install did not finish (${tables} tables); trying the official console installer"
  docker exec "$GLPI" php /var/www/glpi/bin/console database:install \
    --db-host="$DB" --db-name=glpi --db-user=glpi --db-password="$DB_PASS" \
    --no-interaction --force 2>&1 | tail -20 | tee -a "$REPORT" || true
  for _ in $(seq 1 60); do
    tables=$(dbq "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='glpi'" || echo 0)
    case "$tables" in ''|*[!0-9]*) tables=0 ;; esac
    [ "$tables" -gt 60 ] && break
    sleep 3
  done
fi
[ "$tables" -gt 60 ] || fail "GLPI database was not installed (tables=${tables})"
rep "GLPI installed: ${tables} tables in schema glpi"

say "waiting for the GLPI web frontend"
web=0
for _ in $(seq 1 60); do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE}/" || true)
  if [ "$code" = "200" ] || [ "$code" = "302" ]; then web=1; break; fi
  sleep 3
done
[ "$web" = "1" ] || fail "GLPI web frontend did not become ready"
rep "frontend ready"

say "enabling the REST API and provisioning an application token"
dbq "UPDATE glpi_configs SET value='1' WHERE name='enable_api'" || true
dbq "INSERT INTO glpi_configs (context,name,value) SELECT 'core','enable_api','1' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM glpi_configs WHERE name='enable_api')" || true
dbq "UPDATE glpi_configs SET value='1' WHERE name='enable_api_login_credentials'" || true
dbq "INSERT INTO glpi_configs (context,name,value) SELECT 'core','enable_api_login_credentials','1' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM glpi_configs WHERE name='enable_api_login_credentials')" || true
dbq "DELETE FROM glpi_apiclients WHERE name='e0-b05'" || true
dbq "INSERT INTO glpi_apiclients (name,app_token,is_active,date_creation,date_mod) VALUES ('e0-b05','${APP_TOKEN}',1,NOW(),NOW())" \
  || dbq "INSERT INTO glpi_apiclients (name,app_token) VALUES ('e0-b05','${APP_TOKEN}')" \
  || fail "cannot provision an application token in glpi_apiclients"
dbq "UPDATE glpi_apiclients SET is_active=1, app_token='${APP_TOKEN}' WHERE name='e0-b05'" || true

# GLPI 10 stores application tokens encrypted with GLPIKey (src/Api/API.php decrypts the
# stored value before comparing it with the App-Token header). Encrypt the token with
# GLPI's own key so that the provisioned client is usable.
ENC_TOKEN=$(docker exec "$GLPI" php -r 'define("GLPI_ROOT", "/var/www/glpi"); require GLPI_ROOT."/inc/based_config.php"; echo (new GLPIKey())->encrypt($argv[1]);' "$APP_TOKEN" 2>/dev/null | tr -d '\r\n')
if [ -n "$ENC_TOKEN" ]; then
  dbq "UPDATE glpi_apiclients SET app_token='${ENC_TOKEN}', is_active=1 WHERE name='e0-b05'" \
    || fail "cannot store the encrypted application token"
  rep "application token encrypted with GLPIKey and stored"
else
  # Fallback: GLPI maps an absent token to the empty string, so an active client with an
  # empty token can bootstrap the API. Recorded explicitly in the report.
  dbq "UPDATE glpi_apiclients SET app_token='', is_active=1 WHERE name='e0-b05'" || true
  APP_TOKEN=""
  rep "WARNING: could not encrypt the token; falling back to the empty-token client"
fi
enabled=$(dbq "SELECT value FROM glpi_configs WHERE name='enable_api' LIMIT 1")
[ "$enabled" = "1" ] || fail "enable_api is not set (value=${enabled})"
row=$(dbq "SELECT id,name,is_active FROM glpi_apiclients WHERE name='e0-b05'" | tr '\t' ' ')
rep "API enabled; application token row: ${row:-not found}"
[ -n "$row" ] || fail "application token row is missing in glpi_apiclients"

BASIC=$(printf '%s' 'glpi:glpi' | base64 | tr -d '\n')
SESS=""
init=""
attempt=0
for _ in $(seq 1 10); do
  attempt=$((attempt + 1))
  init=$(curl -sS --max-time 15 -X GET "${BASE}/apirest.php/initSession" \
    -H "App-Token: ${APP_TOKEN}" -H "Authorization: Basic ${BASIC}" || true)
  SESS=$(printf '%s' "$init" | jq -r '.session_token // empty' 2>/dev/null || true)
  [ -n "$SESS" ] && break
  if [ "$attempt" = "5" ]; then
    say "restarting GLPI to drop any cached API configuration"
    docker restart "$GLPI" >/dev/null 2>&1 || true
    sleep 10
  fi
  sleep 3
done
if [ -z "$SESS" ]; then
  printf '%s\n' "$init" | head -c 500 | tee -a "$REPORT"
  fail "initSession failed (no session_token)"
fi
rep "initSession: session token received for the default glpi admin"

call() {
  local method="$1" path="$2" body="${3:-}"
  local resp
  if [ -n "$body" ]; then
    resp=$(curl -sS --max-time 20 -w $'\n%{http_code}' -X "$method" "${BASE}/apirest.php/${path}" \
      -H "App-Token: ${APP_TOKEN}" -H "Session-Token: ${SESS}" \
      -H 'Content-Type: application/json' -d "$body")
  else
    resp=$(curl -sS --max-time 20 -w $'\n%{http_code}' -X "$method" "${BASE}/apirest.php/${path}" \
      -H "App-Token: ${APP_TOKEN}" -H "Session-Token: ${SESS}")
  fi
  CODE="${resp##*$'\n'}"
  BODY="${resp%$'\n'*}"
}

say "creating an ITAM asset (Computer) through the REST API"
call POST "Computer" '{"input":{"name":"e0-b05-host","serial":"E0SN-B05","otherserial":"INV-B05","manufacturer":"E0 Vendor"}}'
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "Computer create: HTTP ${CODE} ${BODY}"
CID=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$CID" ] || fail "Computer create returned no id: ${BODY}"
rep "Computer created: id=${CID}"

say "probing duplicate-asset protection (same name twice)"
call POST "Computer" '{"input":{"name":"e0-b05-host","serial":"E0SN-B05-DUP","otherserial":"INV-B05-DUP","manufacturer":"E0 Vendor"}}'
DUP_CODE="$CODE"
if [ "$DUP_CODE" = "200" ] || [ "$DUP_CODE" = "201" ]; then
  rep "provider note: GLPI accepted a duplicate asset name (HTTP ${DUP_CODE}); asset de-duplication must be enforced by the UnifiedOps asset registry (natural key), not by the provider"
else
  rep "duplicate asset rejected by GLPI (HTTP ${DUP_CODE}); provider enforces unique asset names"
fi

say "creating a ticket with ITIL fields through the REST API"
call POST "Ticket" '{"input":{"name":"E0 B-05 incident","content":"E0 verification ticket","type":1,"urgency":3,"impact":4,"status":1}}'
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "Ticket create: HTTP ${CODE} ${BODY}"
TID=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$TID" ] || fail "Ticket create returned no id: ${BODY}"
rep "Ticket created: id=${TID}"

say "linking the ticket to the asset"
call POST "Item_Ticket" "{\"input\":{\"itemtype\":\"Computer\",\"items_id\":${CID},\"tickets_id\":${TID}}}"
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "Item_Ticket create: HTTP ${CODE} ${BODY}"
LID=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$LID" ] || fail "Item_Ticket create returned no id: ${BODY}"

call GET "Item_Ticket/${LID}"
[ "$CODE" = "200" ] || fail "Item_Ticket read-back: HTTP ${CODE} ${BODY}"
ltype=$(printf '%s' "$BODY" | jq -r '.itemtype // empty')
litem=$(printf '%s' "$BODY" | jq -r '.items_id // empty')
lticket=$(printf '%s' "$BODY" | jq -r '.tickets_id // empty')
[ "$ltype" = "Computer" ] || fail "link itemtype=${ltype}, expected Computer"
[ "$litem" = "$CID" ] || fail "link items_id=${litem}, expected ${CID}"
[ "$lticket" = "$TID" ] || fail "link tickets_id=${lticket}, expected ${TID}"
rep "link persisted: Item_Ticket id=${LID} -> Computer ${CID} <-> Ticket ${TID}"

say "reading the ticket back and checking ITIL fields"
call GET "Ticket/${TID}"
[ "$CODE" = "200" ] || fail "Ticket read-back: HTTP ${CODE} ${BODY}"
ttype=$(printf '%s' "$BODY" | jq -r '.type // empty')
turgency=$(printf '%s' "$BODY" | jq -r '.urgency // empty')
timpact=$(printf '%s' "$BODY" | jq -r '.impact // empty')
tpriority=$(printf '%s' "$BODY" | jq -r '.priority // empty')
tstatus=$(printf '%s' "$BODY" | jq -r '.status // empty')
tdate=$(printf '%s' "$BODY" | jq -r '.date // empty')
[ "$ttype" = "1" ] || fail "ticket type=${ttype}, expected 1 (incident)"
[ "$turgency" = "3" ] || fail "ticket urgency=${turgency}, expected 3"
[ "$timpact" = "4" ] || fail "ticket impact=${timpact}, expected 4"
[ -n "$tpriority" ] && [ "$tpriority" != "null" ] || fail "ticket priority is not computed"
[ -n "$tstatus" ] && [ "$tstatus" != "null" ] || fail "ticket status is missing"
[ -n "$tdate" ] && [ "$tdate" != "null" ] || fail "ticket creation date is missing"
rep "ITIL fields: type=${ttype} urgency=${turgency} impact=${timpact} priority=${tpriority} status=${tstatus} date=${tdate}"

call GET "Ticket/${TID}/Item_Ticket"
if [ "$CODE" = "200" ]; then
  linked=$(printf '%s' "$BODY" | jq -r 'if (type == "array") then length else 0 end')
  rep "Ticket/${TID}/Item_Ticket returns ${linked} linked item(s)"
else
  rep "Ticket/${TID}/Item_Ticket is not exposed (HTTP ${CODE}); link verified through Item_Ticket/${LID}"
fi

rep "SCOPE NOTE: idempotent ticket creation (no duplicates on retry) is not a native GLPI capability; it must be implemented by the UnifiedOps core (canonical identifier / provider_ref), which is not part of E0 yet. Provider-side ticket creation, asset link and ITIL fields are verified."
rep "PASS B-05: GLPI 10.0.28 - Computer created, Ticket created with ITIL fields (type/urgency/impact/priority/status/date), Ticket<->Computer link persisted and read back"
exit 0
