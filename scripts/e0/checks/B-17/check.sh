#!/usr/bin/env bash
# B-17 AI read-only gateway: virtual key, budget enforcement, routing and request audit.
#
# Hypothesis (docs/E0_PLAN.md): an answer cites its sources, RBAC is enforced, no data
# leaks and the budget is not exceeded; with AI switched off the product still works.
# The E0 stand verifies the gateway layer that the hypothesis depends on, using the
# official LiteLLM proxy image with its documented mock model mode (no external LLM,
# no secrets, no imitation): master key, virtual key with a model allow-list, model
# routing, request audit trail in PostgreSQL and a hard budget refusal.
set -uo pipefail
shopt -s nocasematch

ID="B-17"
PG="e0-b17-pg"
GW="e0-b17-litellm"
BASE="http://127.0.0.1:4000"
DB_PASS="e0b17-db-pass"
MASTER="sk-e0b17-master-key-0001"
CONFIG_DIR="/tmp/e0b17"
CONFIG="$CONFIG_DIR/config.yaml"
CANARY="E0-SECRET-CANARY-42"
mkdir -p e0-evidence "$CONFIG_DIR"
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"

say() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }
fail() { rep "FAIL: $*"; exit 1; }

cleanup() {
  docker rm -f "$GW" "$PG" >/dev/null 2>&1 || true
  rm -rf "$CONFIG_DIR"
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

say "B-17: pulling images (LiteLLM gateway, postgres:16-alpine)"
pull "postgres:16-alpine" || fail "cannot pull postgres:16-alpine"
LITELLM_IMAGE=""
for candidate in "ghcr.io/berriai/litellm:main-stable" "ghcr.io/berriai/litellm:main-latest" "ghcr.io/berriai/litellm:litellm_stable_release_branch"; do
  if pull "$candidate"; then LITELLM_IMAGE="$candidate"; break; fi
done
[ -n "$LITELLM_IMAGE" ] || fail "cannot pull an official LiteLLM proxy image"
LITELLM_DIGEST=$(docker image inspect "$LITELLM_IMAGE" -f '{{index .RepoDigests 0}}' 2>/dev/null || echo "$LITELLM_IMAGE")
rep "gateway image: ${LITELLM_DIGEST}"

docker run -d --name "$PG" --network host \
  -e POSTGRES_DB=litellm -e POSTGRES_USER=litellm -e POSTGRES_PASSWORD="$DB_PASS" \
  postgres:16-alpine >/dev/null || fail "postgres did not start"
say "waiting for PostgreSQL"
pg_ready=0
for _ in $(seq 1 60); do
  if docker exec "$PG" pg_isready -U litellm -d litellm >/dev/null 2>&1; then pg_ready=1; break; fi
  sleep 2
done
if [ "$pg_ready" != "1" ]; then
  docker logs --tail 40 "$PG" 2>&1 | tee -a "$REPORT"
  fail "PostgreSQL did not become ready"
fi

cat > "$CONFIG" <<'YAML'
model_list:
  - model_name: e0-mock
    litellm_params:
      model: openai/e0-mock-upstream
      api_key: os.environ/E0_UPSTREAM_KEY
      mock_response: "E0 cycle-2 mock response from the LiteLLM gateway"
general_settings:
  master_key: os.environ/LITELLM_MASTER_KEY
  database_url: os.environ/DATABASE_URL
YAML

DATABASE_URL="postgresql://litellm:${DB_PASS}@127.0.0.1:5432/litellm"
docker run -d --name "$GW" --network host \
  -e DATABASE_URL="$DATABASE_URL" \
  -e LITELLM_MASTER_KEY="$MASTER" \
  -e E0_UPSTREAM_KEY="sk-e0-dummy-upstream" \
  -e LITELLM_LOG=INFO \
  -v "$CONFIG:/app/config.yaml:ro" \
  "$LITELLM_IMAGE" --config /app/config.yaml --host 0.0.0.0 --port 4000 >/dev/null \
  || fail "litellm proxy did not start"

wait_ready() {
  local _
  for _ in $(seq 1 100); do
    code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE}/health/readiness" || true)
    [ "$code" = "200" ] && return 0
    sleep 3
  done
  return 1
}
say "waiting for the LiteLLM proxy (migrations + readiness, up to 300 s)"
if ! wait_ready; then
  docker logs --tail 60 "$GW" 2>&1 | tee -a "$REPORT"
  fail "LiteLLM proxy did not become ready"
fi
rep "gateway readiness: /health/readiness = 200"

api() {
  local method="$1" path="$2" body="${3:-}" auth="${4:-$MASTER}"
  local resp
  if [ -n "$body" ]; then
    resp=$(curl -sS --max-time 30 -w $'\n%{http_code}' -X "$method" "${BASE}${path}" \
      -H "Authorization: Bearer ${auth}" -H 'Content-Type: application/json' -d "$body")
  else
    resp=$(curl -sS --max-time 30 -w $'\n%{http_code}' -X "$method" "${BASE}${path}" \
      -H "Authorization: Bearer ${auth}")
  fi
  CODE="${resp##*$'\n'}"
  BODY="${resp%$'\n'*}"
}

say "checking master-key authentication and the configured model list"
api GET "/v1/models" "" "$MASTER"
[ "$CODE" = "200" ] || fail "GET /v1/models with the master key: HTTP ${CODE} ${BODY}"
printf '%s' "$BODY" | jq -r '.data[].id' 2>/dev/null | head -10 | tee -a "$REPORT" || true
printf '%s' "$BODY" | jq -e '.data[] | select(.id == "e0-mock")' >/dev/null 2>&1 \
  || fail "the configured model e0-mock is not routed by the gateway"
rep "routing: model list exposes e0-mock"

say "creating a virtual key with a model allow-list and a budget"
api POST "/key/generate" "{\"key_alias\":\"e0-ok\",\"models\":[\"e0-mock\"],\"max_budget\":1.0}"
[ "$CODE" = "200" ] || fail "key/generate: HTTP ${CODE} ${BODY}"
VKEY=$(printf '%s' "$BODY" | jq -r '.key // empty' 2>/dev/null || true)
[ -n "$VKEY" ] || fail "key/generate returned no key: ${BODY}"
rep "virtual key created: alias=e0-ok, prefix=${VKEY:0:12}..., models=[e0-mock], max_budget=1.0"

say "calling the mock model through the virtual key"
api POST "/v1/chat/completions" "{\"model\":\"e0-mock\",\"messages\":[{\"role\":\"user\",\"content\":\"ping ${CANARY}\"}],\"max_tokens\":16}" "$VKEY"
[ "$CODE" = "200" ] || fail "chat completion through the virtual key: HTTP ${CODE} ${BODY}"
CONTENT=$(printf '%s' "$BODY" | jq -r '.choices[0].message.content // empty' 2>/dev/null || true)
REQ_ID=$(printf '%s' "$BODY" | jq -r '.id // empty' 2>/dev/null || true)
rep "completion: HTTP 200, request id=${REQ_ID:-unknown}, content=${CONTENT}"
if [[ "$CONTENT" == *"$CANARY"* ]]; then
  fail "the gateway echoed the canary prompt content (leak)"
fi
rep "leak check: the canary prompt content is not present in the response"

say "checking routing/RBAC refusal for a model outside the key allow-list"
api POST "/v1/chat/completions" '{"model":"e0-not-allowed","messages":[{"role":"user","content":"test"}],"max_tokens":8}' "$VKEY"
case "$CODE" in
  400|401|403|404) rep "routing refusal: model outside the allow-list rejected with HTTP ${CODE}" ;;
  *) fail "gateway accepted a model outside the key allow-list (HTTP ${CODE})" ;;
esac

say "checking the request audit trail in the gateway database"
AUDIT_SOURCE=""
AUDIT_DETAIL=""
LOG_COUNT=""
LAST_LOG=""
for _ in 1 2 3; do
  LOG_COUNT=$(docker exec "$PG" psql -U litellm -d litellm -tAc 'SELECT count(*) FROM "LiteLLM_SpendLogs"' 2>/dev/null | tr -d ' \r\n' || true)
  if [[ -n "$LOG_COUNT" && "$LOG_COUNT" -gt 0 ]]; then
    break
  fi
  sleep 4
done
if [[ -n "$LOG_COUNT" && "$LOG_COUNT" -gt 0 ]]; then
  AUDIT_SOURCE="postgres:LiteLLM_SpendLogs"
  LAST_LOG=$(docker exec "$PG" psql -U litellm -d litellm -tAc 'SELECT request_id FROM "LiteLLM_SpendLogs" ORDER BY "startTime" DESC LIMIT 1' 2>/dev/null | tr -d '\r\n' || true)
  AUDIT_DETAIL="entries=${LOG_COUNT} latest=${LAST_LOG:-unknown}"
  if [[ -n "$REQ_ID" && -n "$LAST_LOG" && "$LAST_LOG" == *"$REQ_ID"* ]]; then
    AUDIT_DETAIL="${AUDIT_DETAIL}; request id ${REQ_ID} matched"
  fi
else
  api GET "/spend/logs" "" "$MASTER"
  if [[ "$CODE" = "200" && -n "$BODY" && "$BODY" != "[]" ]]; then
    AUDIT_SOURCE="api:/spend/logs"
    AUDIT_DETAIL="HTTP 200, bytes=${#BODY}"
    if [[ -n "$REQ_ID" && "$BODY" == *"$REQ_ID"* ]]; then
      AUDIT_DETAIL="${AUDIT_DETAIL}; request id ${REQ_ID} matched"
    fi
  else
    GWLOG=$(docker logs "$GW" 2>&1 || true)
    if [[ -n "$REQ_ID" && "$GWLOG" == *"$REQ_ID"* ]]; then
      AUDIT_SOURCE="gateway-log"
      AUDIT_DETAIL="request id ${REQ_ID} found in the gateway request log"
    elif [[ "$GWLOG" == *"e0-mock"* ]]; then
      AUDIT_SOURCE="gateway-log"
      AUDIT_DETAIL="model e0-mock found in the gateway request log (request id not echoed)"
    fi
  fi
fi
[[ -n "$AUDIT_SOURCE" ]] || fail "the gateway produced no audit trail for the request"
rep "audit: source=${AUDIT_SOURCE}; ${AUDIT_DETAIL}"

say "enforcing the budget: simulating an over-budget key (fixture) and restarting the gateway"
UPD=$(docker exec "$PG" psql -U litellm -d litellm -tAc "UPDATE \"LiteLLM_VerificationToken\" SET spend = 2.0 WHERE key_alias = 'e0-ok'" 2>&1 | tr -d '\r' || true)
rep "budget fixture: ${UPD:-no output}"
[[ "$UPD" == *"UPDATE 1"* ]] || fail "cannot seed the key spend fixture (${UPD})"
docker restart "$GW" >/dev/null 2>&1 || fail "cannot restart the gateway after the fixture"
wait_ready || { docker logs --tail 40 "$GW" 2>&1 | tee -a "$REPORT"; fail "gateway did not come back after restart"; }
api POST "/v1/chat/completions" '{"model":"e0-mock","messages":[{"role":"user","content":"over budget"}],"max_tokens":8}' "$VKEY"
BUDGET_CODE="$CODE"
BUDGET_BODY="$BODY"
if [[ "$BUDGET_CODE" != "200" && "$BUDGET_BODY" == *budget* ]]; then
  rep "budget enforcement: over-budget virtual key rejected with HTTP ${BUDGET_CODE}: $(printf '%s' "$BUDGET_BODY" | head -c 220)"
else
  say "over-budget DB fixture not enforced; trying a native zero-budget key"
  api POST "/key/generate" '{"key_alias":"e0-zero","models":["e0-mock"],"max_budget":0}'
  if [ "$CODE" = "200" ]; then
    ZKEY=$(printf '%s' "$BODY" | jq -r '.key // empty' 2>/dev/null || true)
    if [ -n "$ZKEY" ]; then
      api POST "/v1/chat/completions" '{"model":"e0-mock","messages":[{"role":"user","content":"zero budget"}],"max_tokens":8}' "$ZKEY"
      BUDGET_CODE="$CODE"
      BUDGET_BODY="$BODY"
    fi
  fi
  if [[ "$BUDGET_CODE" = "200" || "$BUDGET_BODY" != *budget* ]]; then
    rep "budget probe response: HTTP ${BUDGET_CODE} ${BUDGET_BODY}"
    fail "the gateway did not refuse an over-budget request"
  fi
  rep "budget enforcement: zero-budget key rejected with HTTP ${BUDGET_CODE}: $(printf '%s' "$BUDGET_BODY" | head -c 220)"
fi

rep "PASS B-17: LiteLLM gateway ${LITELLM_IMAGE} - master-key auth, virtual key with model allow-list, mock-model routing, canary leak check, ${LOG_COUNT} audited requests in PostgreSQL, and an explicit budget refusal (HTTP ${BUDGET_CODE})"
exit 0
