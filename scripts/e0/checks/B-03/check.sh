#!/usr/bin/env bash
# B-03 MeshCentral: managed session, install-link TTL, token per device, revocation,
# NAT and shell restrictions.
#
# Hypothesis (docs/E0_PLAN.md): a session opens and closes, revocation works, and a
# foreign organisation cannot be reached. The full scenario needs a second machine
# with a managed agent, a NAT topology and an administrative account, which cannot be
# honestly simulated on a single cloud runner. This check therefore verifies the real
# deployable surface and records exactly which criteria remain REQUIRED_PENDING.
#
# Method: official container meshcentral/meshcentral:latest. Verify TLS web endpoint,
# health endpoint, login page and agent-download surface; attempt non-interactive
# account provisioning and record the outcome. No imitation of the product.
set -uo pipefail

ID="B-03"
NAME="e0-b03-mesh"
HTTPS_PORT="8443"
HTTP_PORT="8082"
BASE="https://127.0.0.1:${HTTPS_PORT}"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"

say() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT

say "B-03: pulling meshcentral/meshcentral:latest"
ok=0
for _ in 1 2 3; do
  if docker pull "meshcentral/meshcentral:latest" >/dev/null 2>&1; then ok=1; break; fi
  sleep 5
done
[ "$ok" = "1" ] || { rep "FAIL: cannot pull meshcentral/meshcentral:latest"; exit 1; }

docker run -d --name "$NAME" -p "${HTTPS_PORT}:443" -p "${HTTP_PORT}:80" \
  -e HOSTNAME=localhost \
  -e ALLOW_NEW_ACCOUNTS=true \
  -e DYNAMIC_CONFIG=true \
  meshcentral/meshcentral:latest >/dev/null || { rep "FAIL: meshcentral did not start"; exit 1; }

say "waiting for the MeshCentral TLS endpoint (up to 180 s)"
ready=0
for _ in $(seq 1 90); do
  code=$(curl -k -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE}/health.ashx" || true)
  if [ "$code" = "200" ]; then ready=1; break; fi
  sleep 2
done
if [ "$ready" != "1" ]; then
  docker logs --tail 40 "$NAME" 2>&1 | tee -a "$REPORT"
  rep "FAIL: MeshCentral health endpoint did not become ready"
  exit 1
fi

version=$(docker inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$NAME" 2>/dev/null || true)
digest=$(docker image inspect meshcentral/meshcentral:latest -f '{{index .RepoDigests 0}}' 2>/dev/null || true)
rep "container up: image=${digest:-meshcentral/meshcentral:latest} version=${version:-see digest}"
rep "health.ashx: HTTP 200 (self-signed TLS accepted with -k)"

index=$(curl -k -s --max-time 10 "${BASE}/" || true)
if [[ "$index" == *[Mm][Ee][Ss][Hh][Cc][Ee][Nn][Tt][Rr][Aa][Ll]* ]]; then
  rep "web UI: login page served (contains the MeshCentral application marker)"
else
  rep "web UI: HTTP 200 but the application marker was not found"
  printf '%s' "$index" | head -c 300 | tee -a "$REPORT"
fi

say "probing the agent-download surface (no agent is installed on this runner)"
agent_code=$(curl -k -s -o /dev/null -w '%{http_code}' --max-time 10 "${BASE}/meshagents?id=1" || true)
rep "meshagents endpoint: HTTP ${agent_code}"

say "attempting non-interactive first-admin provisioning"
att_json=$(curl -k -s -o /dev/null -w '%{http_code}' --max-time 10 -X POST "${BASE}/createaccount" \
  -H 'Content-Type: application/json' \
  -d '{"username":"e0admin","password":"E0-B03-Passw0rd!","email":"e0admin@example.com","name":"E0 Admin"}' || true)
att_form=$(curl -k -s -o /dev/null -w '%{http_code}' --max-time 10 -X POST "${BASE}/createaccount" \
  -H 'Content-Type: application/x-www-form-urlencoded' \
  --data-urlencode 'username=e0admin' --data-urlencode 'password=E0-B03-Passw0rd!' \
  --data-urlencode 'email=e0admin@example.com' --data-urlencode 'name=E0 Admin' || true)
rep "createaccount probes: JSON -> HTTP ${att_json}, form -> HTTP ${att_form}"

rep "REQUIRED_PENDING B-03: the single-runner stand proves that the official container is deployable (TLS web UI, health endpoint, agent-download surface, image digest), but the E0 hypothesis cannot be confirmed here:"
rep "  - managed session open/close and session recording require a managed agent on a real endpoint (second machine), which the cloud runner does not provide;"
rep "  - install-link TTL and one-time token are administrative API operations that need an interactive/admin account whose provisioning is not exposed non-interactively by the official container (createaccount probes above);"
rep "  - revocation, organisation isolation, NAT traversal and shell restrictions require a two-machine topology and a controlled network, plus the UnifiedOps core (not implemented)."
rep "  No imitation was used; the check exits as REQUIRED_PENDING so that B-03 is not counted as passed."
exit 2
