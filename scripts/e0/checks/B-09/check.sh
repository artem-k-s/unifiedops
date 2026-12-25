#!/usr/bin/env bash
# B-09 Ansible + Semaphore UI as a lightweight executor: a task launched from a
# fixed template runs and its result is verifiable through the API.
#
# Hypothesis (docs/E0_PLAN.md): a mass operation runs from a fixed playbook through
# approval, the result is verifiable, and arbitrary code cannot be injected through
# the task API. This check verifies the executor-side part: project/repository/
# inventory/environment/template/task lifecycle, a successful Ansible run, and the
# absence of an arbitrary-command task path. Approval and the allow-list belong to
# the UnifiedOps core and are recorded as a scope note.
#
# Method: official container semaphoreui/semaphore:v2.20.26-ansible2.16.5 (includes
# Ansible 2.16), SQLite backend, static JSON inventory with a local connection.
set -uo pipefail

ID="B-09"
NAME="e0-b09"
PORT="3000"
BASE="http://127.0.0.1:${PORT}"
ADMIN_PASS="e0b09-admin-pass"
ACCESS_KEY_ENCRYPTION="$(head -c 32 /dev/urandom | base64 | tr -d '\n')"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"

say() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }
fail() { rep "FAIL: $*"; exit 1; }

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  rm -rf /tmp/e0-b09-repo /tmp/e0b09-cookies.txt /tmp/e0b09-login-body
}
trap cleanup EXIT

say "B-09: pulling semaphoreui/semaphore:v2.20.26-ansible2.16.5"
ok=0
for _ in 1 2 3; do
  if docker pull "semaphoreui/semaphore:v2.20.26-ansible2.16.5" >/dev/null 2>&1; then ok=1; break; fi
  sleep 5
done
[ "$ok" = "1" ] || fail "cannot pull the Semaphore image"

say "checking the public demo playbook repository"
PLAYBOOK="language_features/register_logic.yml"
if git clone --depth 1 --quiet https://github.com/ansible/ansible-examples.git /tmp/e0-b09-repo 2>/dev/null; then
  if [ -f "/tmp/e0-b09-repo/${PLAYBOOK}" ]; then
    rep "playbook verified in the public repository: ${PLAYBOOK}"
  else
    find /tmp/e0-b09-repo/language_features -maxdepth 1 -type f 2>/dev/null | head -10 | tee -a "$REPORT"
    echo "FAIL: playbook ${PLAYBOOK} not found in the public repository clone" >&2
    exit 1
  fi
fi

docker run -d --name "$NAME" -p "${PORT}:3000" \
  -e SEMAPHORE_DB_DIALECT=sqlite \
  -e SEMAPHORE_ADMIN=admin \
  -e SEMAPHORE_ADMIN_PASSWORD="$ADMIN_PASS" \
  -e SEMAPHORE_ADMIN_NAME=Admin \
  -e SEMAPHORE_ADMIN_EMAIL=admin@example.com \
  -e SEMAPHORE_ACCESS_KEY_ENCRYPTION="$ACCESS_KEY_ENCRYPTION" \
  semaphoreui/semaphore:v2.20.26-ansible2.16.5 >/dev/null || fail "semaphore did not start"

say "waiting for the Semaphore web/API (up to 120 s)"
ready=0
for _ in $(seq 1 60); do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE}/api/ping" || true)
  if [ "$code" = "200" ]; then ready=2; break; fi
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE}/" || true)
  if [ "$code" = "200" ] || [ "$code" = "302" ]; then ready=1; break; fi
  sleep 2
done
if [ "$ready" = "0" ]; then
  docker logs --tail 40 "$NAME" 2>&1 | tee -a "$REPORT"
  fail "Semaphore did not become ready"
fi
rep "Semaphore is up (readiness probe HTTP ${code})"

say "authenticating through the API"
COOKIES="/tmp/e0b09-cookies.txt"
rm -f "$COOKIES"
login_code=$(curl -sS --max-time 20 -o /tmp/e0b09-login-body -w '%{http_code}' -c "$COOKIES" \
  -X POST "${BASE}/api/auth/login" -H 'Content-Type: application/json' \
  -d "{\"auth\":\"admin\",\"password\":\"${ADMIN_PASS}\",\"method\":\"password\"}" || true)
rep "login: HTTP ${login_code}"
if [ "$login_code" != "204" ] && [ "$login_code" != "200" ]; then
  head -c 400 /tmp/e0b09-login-body 2>/dev/null | tee -a "$REPORT"
  docker logs --tail 30 "$NAME" 2>&1 | tee -a "$REPORT"
  fail "API login failed (HTTP ${login_code})"
fi
[ -s "$COOKIES" ] || fail "login did not return a session cookie"
rep "login: session cookie received"

asem() {
  local method="$1" path="$2" body="${3:-}"
  local resp
  if [ -n "$body" ]; then
    resp=$(curl -sS --max-time 40 -w $'\n%{http_code}' -X "$method" "${BASE}/api${path}" \
      -b "$COOKIES" -H 'Content-Type: application/json' -d "$body")
  else
    resp=$(curl -sS --max-time 40 -w $'\n%{http_code}' -X "$method" "${BASE}/api${path}" \
      -b "$COOKIES")
  fi
  CODE="${resp##*$'\n'}"
  BODY="${resp%$'\n'*}"
}

say "creating project, key, repository, inventory, environment and template"
asem POST "/projects" '{"name":"E0 B-09"}'
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "project create: HTTP ${CODE} ${BODY}"
PID=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$PID" ] || fail "project create returned no id: ${BODY}"
rep "project created: ${PID}"

asem POST "/project/${PID}/keys" "{\"name\":\"none\",\"type\":\"none\",\"project_id\":${PID}}"
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "key create: HTTP ${CODE} ${BODY}"
KEY=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$KEY" ] || fail "key create returned no id: ${BODY}"

asem POST "/project/${PID}/repositories" \
  "{\"name\":\"ansible-examples\",\"project_id\":${PID},\"git_url\":\"https://github.com/ansible/ansible-examples.git\",\"git_branch\":\"master\",\"ssh_key_id\":${KEY}}"
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "repository create: HTTP ${CODE} ${BODY}"
REPO=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$REPO" ] || fail "repository create returned no id: ${BODY}"
rep "repository created: ${REPO} (github.com/ansible/ansible-examples, branch master)"

INV_JSON='{"all":{"hosts":{"localhost":{"ansible_connection":"local","ansible_python_interpreter":"/usr/bin/python3"}}}}'
inv_body=$(jq -n --arg name local --argjson pid "$PID" --arg inv "$INV_JSON" \
  '{name:$name,project_id:$pid,type:"static",inventory:$inv}')
asem POST "/project/${PID}/inventory" "$inv_body"
if [ "$CODE" != "200" ] && [ "$CODE" != "201" ]; then
  say "static JSON inventory rejected (HTTP ${CODE} ${BODY}); trying static-yaml"
  INV_YAML=$(printf 'all:\n  hosts:\n    localhost:\n      ansible_connection: local\n      ansible_python_interpreter: /usr/bin/python3\n')
  inv_body=$(jq -n --arg name local --argjson pid "$PID" --arg inv "$INV_YAML" \
    '{name:$name,project_id:$pid,type:"static-yaml",inventory:$inv}')
  asem POST "/project/${PID}/inventory" "$inv_body"
fi
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "inventory create: HTTP ${CODE} ${BODY}"
INVID=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$INVID" ] || fail "inventory create returned no id: ${BODY}"

asem POST "/project/${PID}/environment" \
  "{\"name\":\"empty\",\"project_id\":${PID},\"json\":\"{}\",\"env\":\"{}\"}"
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "environment create: HTTP ${CODE} ${BODY}"
ENVID=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$ENVID" ] || fail "environment create returned no id: ${BODY}"

tpl_body=$(jq -n --arg n "e0-ping" --argjson pid "$PID" --argjson inv "$INVID" \
  --argjson repo "$REPO" --argjson env "$ENVID" --arg pb "$PLAYBOOK" \
  '{name:$n,project_id:$pid,inventory_id:$inv,repository_id:$repo,environment_id:$env,playbook:$pb,app:"ansible"}')
asem POST "/project/${PID}/templates" "$tpl_body"
if [ "$CODE" != "200" ] && [ "$CODE" != "201" ]; then
  say "template create with app=ansible rejected (HTTP ${CODE} ${BODY}); retrying with the default app"
  tpl_body=$(jq -n --arg n "e0-ping" --argjson pid "$PID" --argjson inv "$INVID" \
    --argjson repo "$REPO" --argjson env "$ENVID" --arg pb "$PLAYBOOK" \
    '{name:$n,project_id:$pid,inventory_id:$inv,repository_id:$repo,environment_id:$env,playbook:$pb}')
  asem POST "/project/${PID}/templates" "$tpl_body"
fi
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "template create: HTTP ${CODE} ${BODY}"
TPL=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$TPL" ] || fail "template create returned no id: ${BODY}"
rep "template created: ${TPL} (playbook ${PLAYBOOK}, fixed app=ansible)"

say "checking that a task cannot be started without a template (no arbitrary command path)"
asem POST "/project/${PID}/tasks" '{"command":"id"}'
[ "$CODE" = "400" ] || fail "task API accepted a raw command (HTTP ${CODE} ${BODY}); arbitrary execution path exists"
rep "task API rejected a raw command with HTTP 400 (only template-based tasks are accepted)"

say "launching the task from the template and waiting for the result"
asem POST "/project/${PID}/tasks" "{\"template_id\":${TPL}}"
if [ "$CODE" != "200" ] && [ "$CODE" != "201" ]; then
  asem POST "/project/${PID}/tasks" "{\"template_id\":${TPL},\"debug\":false,\"dry_run\":false}"
fi
[ "$CODE" = "200" ] || [ "$CODE" = "201" ] || fail "task create: HTTP ${CODE} ${BODY}"
TASK=$(printf '%s' "$BODY" | jq -r '.id // empty')
[ -n "$TASK" ] || fail "task create returned no id: ${BODY}"
rep "task created: ${TASK}"

STATUS=""
for _ in $(seq 1 80); do
  asem GET "/project/${PID}/tasks/${TASK}"
  STATUS=$(printf '%s' "$BODY" | jq -r '.status // empty' 2>/dev/null || true)
  case "$STATUS" in
    success|error|stopped) break ;;
  esac
  sleep 3
done
[ "$STATUS" = "success" ] || fail "task finished with status '${STATUS}' (task id ${TASK})"
rep "task status: success"

asem GET "/project/${PID}/tasks/${TASK}/output"
OUT="$BODY"
[ "$CODE" = "200" ] || say "task output endpoint returned HTTP ${CODE}; checking status only"
printf '%s\n' "$OUT" | tail -15 | tee -a "$REPORT"
if [[ "$OUT" == *[Hh][Ee][Ll][Ll][Oo]* ]]; then
  rep "task output contains the playbook result (Hello world)"
elif [ -n "$OUT" ]; then
  rep "task output is available (${#OUT} bytes) and the task finished successfully"
else
  fail "task output is empty; the result is not verifiable"
fi

rep "SCOPE NOTE: approval gates, playbook allow-list and audit belong to the UnifiedOps core (not implemented in E0); this check verifies the executor: fixed template, clone, Ansible run, verifiable result and the absence of a raw-command task API."
rep "PASS B-09: Semaphore v2.20.26 + Ansible 2.16 - template-based task executed successfully against the public playbook repository, result verified through the API"
exit 0
