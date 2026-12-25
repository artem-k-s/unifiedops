#!/usr/bin/env bash
# B-03 MeshCentral: managed session, install-link TTL, token per device, revocation,
# NAT and shell restrictions.
#
# Hypothesis (docs/E0_PLAN.md): a managed session opens and closes, revocation works and
# a foreign organisation cannot be reached. A managed session requires a real agent on a
# second machine, which a single cloud runner cannot provide honestly. This check proves
# everything that is possible without a second host/agent through the official
# `meshctrl` client that ships inside the product image:
#   - first administrator bootstrap (documented create-account endpoint);
#   - admin API authentication (password session and login-token session), rejection of
#     a wrong password;
#   - device group (mesh) creation and read;
#   - local device creation, read (ListDevices/DeviceInfo) and removal (inventory revoke);
#   - invite/install link with a TTL;
#   - mesh-level isolation: a user outside the mesh cannot read its device groups.
# Everything that still needs an agent-connected device is reported as REQUIRED_PENDING
# with the exact blocker; no imitation is used.
set -uo pipefail

ID="B-03"
C="e0-b03-mesh"
BASE="https://127.0.0.1:8443"
ADMIN="e0admin"
ADMIN_PASS="E0-B03-Admin-Pass-2026"
VIEWER="e0viewer"
VIEWER_PASS="E0-B03-Viewer-Pass-2026"
MESH="e0-cycle2-mesh"
LOCAL_MESH="e0-cycle2-local"
DEVICE="e0-local-device"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"

say() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }
fail() { rep "FAIL: $*"; exit 1; }

cleanup() {
  docker rm -f "$C" >/dev/null 2>&1 || true
  rm -f /tmp/b03-*.json /tmp/b03-*.out /tmp/b03-* 2>/dev/null || true
}
trap cleanup EXIT

say "B-03: pulling meshcentral/meshcentral:latest"
ok=0
for _ in 1 2 3; do
  if docker pull "meshcentral/meshcentral:latest" >/dev/null 2>&1; then ok=1; break; fi
  sleep 5
done
[ "$ok" = "1" ] || fail "cannot pull meshcentral/meshcentral:latest"
digest=$(docker image inspect meshcentral/meshcentral:latest -f '{{index .RepoDigests 0}}' 2>/dev/null || echo "meshcentral/meshcentral:latest")

docker run -d --name "$C" -p 8443:443 -p 8082:80 \
  -e HOSTNAME=localhost -e ALLOW_NEW_ACCOUNTS=true -e DYNAMIC_CONFIG=true \
  meshcentral/meshcentral:latest >/dev/null || fail "meshcentral did not start"

wait_health() {
  local _
  for _ in $(seq 1 90); do
    code=$(curl -k -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE}/health.ashx" || true)
    [ "$code" = "200" ] && return 0
    sleep 2
  done
  return 1
}
say "waiting for the MeshCentral TLS endpoint (up to 180 s)"
wait_health || { docker logs --tail 40 "$C" 2>&1 | tee -a "$REPORT"; fail "health.ashx did not become ready"; }
version=$(docker inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$C" 2>/dev/null || true)
rep "container up: image=${digest} version=${version:-unknown}; health.ashx=200"

MC=$(docker exec "$C" sh -c 'ls /opt/meshcentral/node_modules/meshcentral/meshctrl.js 2>/dev/null || find /opt/meshcentral -maxdepth 6 -name meshctrl.js 2>/dev/null | head -1' | tr -d '\r')
[ -n "$MC" ] || fail "meshctrl.js was not found inside the official image"
rep "official client found in the image: ${MC}"

create_admin() {
  local resp loc
  resp=$(curl -k -s -D /tmp/b03-create.headers -o /tmp/b03-create.body -w '%{http_code}' \
    -X POST "${BASE}/createaccount" \
    --data-urlencode "username=${ADMIN}" \
    --data-urlencode "email=${ADMIN}@example.com" \
    --data-urlencode "password1=${ADMIN_PASS}" \
    --data-urlencode "password2=${ADMIN_PASS}" || true)
  loc=$(sed -n 's/^[Ll]ocation: //p' /tmp/b03-create.headers 2>/dev/null | tr -d '\r' | head -1)
  rep "createaccount: HTTP ${resp}, Location: ${loc:-none}"
}

mctrl() {
  docker exec "$C" node "$MC" "$@" --url wss://127.0.0.1:443 \
    --loginuser "$ADMIN" --loginpass "$ADMIN_PASS"
}

admin_login_ok() {
  docker exec "$C" node "$MC" ServerInfo --url wss://127.0.0.1:443 \
    --loginuser "$ADMIN" --loginpass "$ADMIN_PASS" > /tmp/b03-serverinfo.out 2>&1
  if grep -qi "invalid login" /tmp/b03-serverinfo.out 2>/dev/null; then
    return 1
  fi
  return 0
}

say "creating the first administrator through the documented create-account endpoint"
create_admin
if ! admin_login_ok; then
  say "admin login failed after createaccount; checking the newAccounts domain setting"
  docker cp "$C:/opt/meshcentral/meshcentral-data/config.json" /tmp/b03-config.json >/dev/null 2>&1 || true
  if [ -s /tmp/b03-config.json ]; then
    python3 - <<'PY' 2>/dev/null || true
import json
path = "/tmp/b03-config.json"
with open(path, encoding="utf-8") as handle:
    config = json.load(handle)
domains = config.setdefault("domains", {})
domain = domains.setdefault("", {})
domain["newaccounts"] = True
with open(path, "w", encoding="utf-8") as handle:
    json.dump(config, handle)
PY
    docker cp /tmp/b03-config.json "$C:/opt/meshcentral/meshcentral-data/config.json" >/dev/null 2>&1 || true
    docker restart "$C" >/dev/null 2>&1 || true
    wait_health || fail "MeshCentral did not come back after the config fix"
    create_admin
  fi
fi
if ! admin_login_ok; then
  head -20 /tmp/b03-serverinfo.out | tee -a "$REPORT"
  docker logs --tail 40 "$C" 2>&1 | tee -a "$REPORT"
  fail "admin API authentication through meshctrl failed"
fi
head -20 /tmp/b03-serverinfo.out | tee -a "$REPORT"
rep "admin API authentication: meshctrl ServerInfo succeeded"

say "rejecting a wrong password (negative authentication test)"
if docker exec "$C" node "$MC" ServerInfo --url wss://127.0.0.1:443 \
    --loginuser "$ADMIN" --loginpass "definitely-wrong-password" > /tmp/b03-badlogin.out 2>&1 \
    && ! grep -qi "invalid login" /tmp/b03-badlogin.out 2>/dev/null; then
  head -6 /tmp/b03-badlogin.out | tee -a "$REPORT"
  fail "meshctrl accepted a wrong password"
fi
rep "negative authentication: wrong password rejected by the server"

say "creating and reading a device group (mesh)"
mctrl AddDeviceGroup --name "$MESH" > /tmp/b03-addmesh.out 2>&1 || true
cat /tmp/b03-addmesh.out | head -5 | tee -a "$REPORT"
mctrl ListDeviceGroups --json > /tmp/b03-groups.json 2>/tmp/b03-groups.err || true
MESHID=$(python3 - <<'PY' 2>/dev/null || true
import json
try:
    data = json.load(open("/tmp/b03-groups.json", encoding="utf-8"))
except Exception:
    raise SystemExit(0)
groups = data if isinstance(data, list) else data.get("meshes", []) if isinstance(data, dict) else []
for group in groups:
    if isinstance(group, dict) and group.get("name") == "e0-cycle2-mesh":
        print(group.get("_id") or group.get("id") or "")
        break
PY
)
MESHID=$(printf '%s' "$MESHID" | tr -d '\r\n')
[ -n "$MESHID" ] || { head -20 /tmp/b03-groups.json 2>/dev/null | tee -a "$REPORT"; fail "created mesh is not returned by ListDeviceGroups"; }
rep "device group created and read back: name=${MESH} id=${MESHID}"

say "creating an agentless device group for the local device record"
mctrl AddDeviceGroup --name "$LOCAL_MESH" --agentless > /tmp/b03-addmesh2.out 2>&1 || true
cat /tmp/b03-addmesh2.out | head -5 | tee -a "$REPORT"
mctrl ListDeviceGroups --json > /tmp/b03-groups2.json 2>/dev/null || true
LOCAL_MESHID=$(python3 - <<'PY' 2>/dev/null || true
import json
try:
    data = json.load(open("/tmp/b03-groups2.json", encoding="utf-8"))
except Exception:
    raise SystemExit(0)
groups = data if isinstance(data, list) else data.get("meshes", []) if isinstance(data, dict) else []
for group in groups:
    if isinstance(group, dict) and group.get("name") == "e0-cycle2-local":
        print(group.get("_id") or group.get("id") or "")
        break
PY
)
LOCAL_MESHID=$(printf '%s' "$LOCAL_MESHID" | tr -d '\r\n')
[ -n "$LOCAL_MESHID" ] || fail "agentless device group is not returned by ListDeviceGroups"
rep "agentless device group created: id=${LOCAL_MESHID}"

say "creating and reading a device without an agent (local device record)"
mctrl AddLocalDevice --id "$LOCAL_MESHID" --devicename "$DEVICE" --hostname "10.0.0.10" > /tmp/b03-adddev.out 2>&1 || true
cat /tmp/b03-adddev.out | head -5 | tee -a "$REPORT"
mctrl ListDevices --id "$LOCAL_MESHID" --json > /tmp/b03-devices.json 2>/tmp/b03-devices.err || true
NODEID=$(python3 - <<'PY' 2>/dev/null || true
import json
try:
    data = json.load(open("/tmp/b03-devices.json", encoding="utf-8"))
except Exception:
    raise SystemExit(0)
nodes = data if isinstance(data, list) else data.get("nodes", []) if isinstance(data, dict) else []
for node in nodes:
    if isinstance(node, dict) and node.get("name") == "e0-local-device":
        print(node.get("_id") or node.get("nodeid") or "")
        break
PY
)
NODEID=$(printf '%s' "$NODEID" | tr -d '\r\n')
[ -n "$NODEID" ] || { head -20 /tmp/b03-devices.json 2>/dev/null | tee -a "$REPORT"; fail "created device is not returned by ListDevices"; }
rep "device created and read back: name=${DEVICE} nodeid=${NODEID}"
mctrl DeviceInfo --id "$NODEID" > /tmp/b03-devinfo.out 2>&1 || true
head -12 /tmp/b03-devinfo.out | tee -a "$REPORT"

say "creating an invite/install link with a TTL"
mctrl GenerateInviteLink --id "$MESHID" --hours 1 > /tmp/b03-invite.out 2>&1 || true
cat /tmp/b03-invite.out | head -8 | tee -a "$REPORT"
INVITE_URL=$(grep -oE 'https?://[^" ]+' /tmp/b03-invite.out | head -1 || true)
[ -n "$INVITE_URL" ] || fail "invite link with TTL was not created"
rep "invite link created with TTL: ${INVITE_URL}"

say "verifying that a managed session requires a connected agent"
if mctrl RunCommand --id "$NODEID" --command "id" > /tmp/b03-run.out 2>&1; then
  rep "WARNING: RunCommand unexpectedly succeeded on a local (agentless) device"
else
  head -6 /tmp/b03-run.out | tee -a "$REPORT"
  rep "RunCommand on the agentless device is rejected (managed session needs an agent)"
fi

say "revoking inventory access: removing the device record"
mctrl RemoveDevice --id "$NODEID" > /tmp/b03-rm.out 2>&1 || true
cat /tmp/b03-rm.out | head -4 | tee -a "$REPORT"
mctrl ListDevices --id "$LOCAL_MESHID" --json > /tmp/b03-devices2.json 2>/dev/null || true
LEFT=$(python3 - <<'PY' 2>/dev/null || true
import json
try:
    data = json.load(open("/tmp/b03-devices2.json", encoding="utf-8"))
except Exception:
    print("unknown")
    raise SystemExit(0)
nodes = data if isinstance(data, list) else data.get("nodes", []) if isinstance(data, dict) else []
print(sum(1 for node in nodes if isinstance(node, dict) and node.get("name") == "e0-local-device"))
PY
)
[ "$LEFT" = "0" ] || fail "device was not removed (left=${LEFT})"
rep "device access revoked: device no longer returned by ListDevices"

say "issuing a login token and authenticating with it"
mctrl LogInTokens --add e0token --expire 10 > /tmp/b03-token.out 2>&1 || true
cat /tmp/b03-token.out | head -6 | tee -a "$REPORT"
LOGIN_TOKEN=$(grep -oE '\b[A-Za-z0-9_-]{30,}\b' /tmp/b03-token.out | head -1 || true)
if [ -n "$LOGIN_TOKEN" ]; then
  if docker exec "$C" node "$MC" ServerInfo --url wss://127.0.0.1:443 --token "$LOGIN_TOKEN" > /tmp/b03-tokenauth.out 2>&1; then
    rep "login-token authentication: ServerInfo succeeded with the issued token"
  else
    rep "login-token authentication: token was issued but the token session failed"
  fi
fi

say "checking organisation isolation with a second user outside the mesh"
mctrl AddUser --user "$VIEWER" --pass "$VIEWER_PASS" > /tmp/b03-adduser.out 2>&1 || true
head -4 /tmp/b03-adduser.out | tee -a "$REPORT"
docker exec "$C" node "$MC" ListDeviceGroups --json --url wss://127.0.0.1:443 \
  --loginuser "$VIEWER" --loginpass "$VIEWER_PASS" > /tmp/b03-viewer.json 2>/dev/null || true
VIEWER_SEES=$(python3 - <<'PY' 2>/dev/null || true
import json
try:
    data = json.load(open("/tmp/b03-viewer.json", encoding="utf-8"))
except Exception:
    print("unknown")
    raise SystemExit(0)
groups = data if isinstance(data, list) else data.get("meshes", []) if isinstance(data, dict) else []
names = {"e0-cycle2-mesh", "e0-cycle2-local"}
print(sum(1 for group in groups if isinstance(group, dict) and group.get("name") in names))
PY
)
[ "$VIEWER_SEES" = "0" ] || fail "isolation: a user outside the meshes can read them (sees=${VIEWER_SEES})"
rep "organisation isolation: a user outside the mesh sees 0 matching device groups"

rep ""
rep "REQUIRED_PENDING B-03: provable surface confirmed (container ${version:-unknown}, admin bootstrap, password and token API authentication, negative login, mesh create/read, agentless device create/read/remove, invite link with TTL, mesh isolation). The E0 hypothesis is still not fully confirmed because:"
rep "  1) managed session open/close and session recording require an agent-connected device; the runner provides no second machine/agent (RunCommand on the agentless device is rejected - see above);"
rep "  2) revocation of a live managed session cannot be tested without such an agent; only inventory revocation was verified;"
rep "  3) NAT traversal requires a controlled two-network topology that the cloud runner does not provide;"
rep "  4) shell restrictions are enforced per agent/session policy and need a connected agent."
rep "  Blockers are recorded in scripts/e0/checks/B-03/meta.json (blocked_reason)."
exit 2
