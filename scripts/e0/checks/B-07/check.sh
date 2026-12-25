#!/usr/bin/env bash
# B-07 - OIDC/MFA: Keycloak with realm-per-organization, OIDC discovery per realm,
# enforced MFA (TOTP), cross-realm login isolation, break-glass administration and an
# identity-provider swap that is pure realm configuration.
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
# Cloud runner only (Docker). Ephemeral stand and ephemeral credentials; nothing real.
# Residual (printed at the end): the product core has no OIDC client yet, so
# application-side provider independence cannot be executed here; only the IdP-side
# scenario is proven.
set -uo pipefail

IMG="keycloak/keycloak:26.8.4"
SUFFIX="$$"
KC="e0-b07-keycloak-${SUFFIX}"
PORT=18080
BASE="http://127.0.0.1:${PORT}"
ROOT="$(mktemp -d /tmp/e0-b07.XXXXXX)"

fail() { printf 'B-07: FAIL: %s\n' "$*" >&2; exit 1; }
ok() { printf 'B-07: OK: %s\n' "$*"; }
step() { printf 'B-07: -- %s\n' "$*"; }

cleanup() {
  docker rm -f "$KC" >/dev/null 2>&1 || true
  rm -rf -- "$ROOT"
}
trap cleanup EXIT INT TERM

command -v docker >/dev/null 2>&1 || fail "docker is not available in this runner"
command -v python3 >/dev/null 2>&1 || fail "python3 is not available in this runner"
command -v jq >/dev/null 2>&1 || fail "jq is not available in this runner"

ADMIN_PW="$(openssl rand -hex 16)"
CLIENT_SECRET="$(openssl rand -hex 16)"
USER_PW="$(openssl rand -hex 16)"
TOTP_SECRET="$(python3 -c 'import base64, os; print(base64.b32encode(os.urandom(20)).decode())')"

cat >"$ROOT/oidc.py" <<'PY'
import base64
import hashlib
import hmac
import json
import struct
import sys
import time
import urllib.error
import urllib.parse
import urllib.request


def _decode(raw):
    raw = raw.strip()
    if not raw:
        return {}
    try:
        return json.loads(raw)
    except ValueError:
        return {"raw": raw[:400]}


def post_form(url, form):
    data = urllib.parse.urlencode(form).encode()
    request = urllib.request.Request(
        url, data=data, headers={"Content-Type": "application/x-www-form-urlencoded"}
    )
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return {"status": response.status, "body": _decode(response.read().decode())}
    except urllib.error.HTTPError as exc:
        return {"status": exc.code, "body": _decode(exc.read().decode())}
    except Exception as exc:  # network problems are reported, not hidden
        return {"status": 0, "body": {"error": str(exc)}}


def get_json(url, token=None):
    headers = {"Authorization": "Bearer " + token} if token else {}
    request = urllib.request.Request(url, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return {"status": response.status, "body": _decode(response.read().decode())}
    except urllib.error.HTTPError as exc:
        return {"status": exc.code, "body": _decode(exc.read().decode())}
    except Exception as exc:
        return {"status": 0, "body": {"error": str(exc)}}


mode = sys.argv[1]
if mode == "discovery":
    base, realm = sys.argv[2], sys.argv[3]
    result = get_json(base + "/realms/" + realm + "/.well-known/openid-configuration")
elif mode == "token":
    base, realm, client_id, secret, user, password = sys.argv[2:8]
    totp = sys.argv[8] if len(sys.argv) > 8 else ""
    form = {
        "grant_type": "password",
        "client_id": client_id,
        "client_secret": secret,
        "username": user,
        "password": password,
        "scope": "openid",
    }
    if totp:
        form["totp"] = totp
    result = post_form(base + "/realms/" + realm + "/protocol/openid-connect/token", form)
elif mode == "master":
    base, user, password = sys.argv[2], sys.argv[3], sys.argv[4]
    result = post_form(
        base + "/realms/master/protocol/openid-connect/token",
        {"grant_type": "password", "client_id": "admin-cli", "username": user, "password": password},
    )
elif mode == "admin":
    base, token, path = sys.argv[2], sys.argv[3], sys.argv[4]
    result = get_json(base + path, token)
elif mode == "adminpost":
    base, token, path, body_path = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5]
    with open(body_path, "r", encoding="utf-8") as handle:
        payload = handle.read().encode()
    request = urllib.request.Request(
        base + path,
        data=payload,
        headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            result = {"status": response.status, "body": _decode(response.read().decode())}
    except urllib.error.HTTPError as exc:
        result = {"status": exc.code, "body": _decode(exc.read().decode())}
    except Exception as exc:
        result = {"status": 0, "body": {"error": str(exc)}}
elif mode == "claims":
    token = sys.argv[2]
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    print(json.dumps(json.loads(base64.urlsafe_b64decode(payload))))
    sys.exit(0)
elif mode == "totp":
    secret = sys.argv[2]
    offset = int(sys.argv[3]) if len(sys.argv) > 3 else 0
    key = base64.b32decode(secret)
    counter = int(time.time()) // 30 + offset
    digest = hmac.new(key, struct.pack(">Q", counter), hashlib.sha1).digest()
    start = digest[-1] & 15
    code = (struct.unpack(">I", digest[start:start + 4])[0] & 0x7FFFFFFF) % 1000000
    print("%06d" % code)
    sys.exit(0)
else:
    sys.exit(2)

print(json.dumps(result))
PY

kc() { docker exec -e HOME=/tmp "$KC" /opt/keycloak/bin/kcadm.sh "$@"; }
container_file() {
  docker exec -i "$KC" sh -c "cat > $1"
}

step "starting Keycloak (${IMG})"
docker pull -q "$IMG" >/dev/null 2>"$ROOT/pull.err" || fail "cannot pull ${IMG}: $(tail -n 2 "$ROOT/pull.err")"
docker run -d --name "$KC" -p "${PORT}:8080" \
  -e KC_BOOTSTRAP_ADMIN_USERNAME=admin \
  -e KC_BOOTSTRAP_ADMIN_PASSWORD="$ADMIN_PW" \
  "$IMG" start-dev --http-port=8080 >/dev/null 2>&1 || fail "cannot start Keycloak"

READY=0
for i in $(seq 1 90); do
  if curl -sf --max-time 3 "${BASE}/health/ready" >/dev/null 2>&1 || curl -sf --max-time 3 "${BASE}/realms/master" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 2
done
if [ "$READY" != 1 ]; then
  docker logs --tail 40 "$KC" >&2 2>&1 || true
  fail "Keycloak did not become ready"
fi
ok "Keycloak is ready on ${BASE}"

step "creating two organization realms"
kc config credentials --server http://127.0.0.1:8080 --realm master --user admin --password "$ADMIN_PW" >"$ROOT/cred.log" 2>&1 \
  || fail "cannot authenticate the admin CLI: $(tail -n 3 "$ROOT/cred.log")"
for realm in org-a org-b; do
  kc create realms -s realm="$realm" -s enabled=true >"$ROOT/realm.log" 2>&1 \
    || fail "cannot create realm ${realm}: $(tail -n 3 "$ROOT/realm.log")"
done
REALMS="$(kc get realms --fields realm --format csv --noquotes 2>/dev/null | tr -d '\r' | tr '\n' ' ')"
case "$REALMS" in
  *org-a*) ;;
  *) fail "realm org-a is missing: ${REALMS}" ;;
esac
case "$REALMS" in
  *org-b*) ;;
  *) fail "realm org-b is missing: ${REALMS}" ;;
esac
ok "realms org-a and org-b exist (realm-per-organization)"

step "creating one OIDC client per realm"
container_file /tmp/client.json <<JSON
{
  "clientId": "e0-app",
  "enabled": true,
  "publicClient": false,
  "secret": "${CLIENT_SECRET}",
  "directAccessGrantsEnabled": true,
  "standardFlowEnabled": true,
  "redirectUris": ["${BASE}/callback"]
}
JSON
for realm in org-a org-b; do
  kc create clients -r "$realm" -f /tmp/client.json >"$ROOT/client.log" 2>&1 \
    || fail "cannot create the OIDC client in ${realm}: $(tail -n 3 "$ROOT/client.log")"
done
ok "OIDC client e0-app exists in both realms"

step "checking OIDC discovery per realm"
DISCOVERY_A="$(python3 "$ROOT/oidc.py" discovery "$BASE" org-a)"
DISCOVERY_B="$(python3 "$ROOT/oidc.py" discovery "$BASE" org-b)"
for pair in "org-a:${DISCOVERY_A}" "org-b:${DISCOVERY_B}"; do
  realm="${pair%%:*}"
  payload="${pair#*:}"
  [ "$(printf '%s' "$payload" | jq -r '.status')" = "200" ] || fail "realm ${realm}: discovery endpoint did not answer 200"
  issuer="$(printf '%s' "$payload" | jq -r '.body.issuer')"
  [ "$issuer" = "${BASE}/realms/${realm}" ] || fail "realm ${realm}: unexpected issuer ${issuer}"
  printf '%s' "$payload" | jq -e '.body.token_endpoint and .body.authorization_endpoint and .body.jwks_uri' >/dev/null \
    || fail "realm ${realm}: discovery document is incomplete"
done
ISSUER_A="$(printf '%s' "$DISCOVERY_A" | jq -r '.body.issuer')"
ISSUER_B="$(printf '%s' "$DISCOVERY_B" | jq -r '.body.issuer')"
[ "$ISSUER_A" != "$ISSUER_B" ] || fail "both realms advertise the same issuer"
ok "each realm exposes its own OIDC discovery document (${ISSUER_A} / ${ISSUER_B})"

step "creating a local user with enforced MFA"
kc create users -r org-a -s username=alice -s enabled=true -s email=alice@e0.test \
  -s emailVerified=true -s firstName=Alice -s lastName=E0 >"$ROOT/user.log" 2>&1 \
  || fail "cannot create the test user: $(tail -n 3 "$ROOT/user.log")"
kc set-password -r org-a --username alice --new-password "$USER_PW" >"$ROOT/pw.log" 2>&1 \
  || fail "cannot set the user password: $(tail -n 3 "$ROOT/pw.log")"
USER_ID="$(kc get users -r org-a -q username=alice --fields id --format csv --noquotes 2>/dev/null | tr -d '\r' | head -n 1)"
[ -n "$USER_ID" ] || fail "cannot resolve the test user id"
kc update "users/${USER_ID}" -r org-a -s 'requiredActions=["CONFIGURE_TOTP"]' >"$ROOT/ra.log" 2>&1 \
  || fail "cannot require TOTP for the test user: $(tail -n 3 "$ROOT/ra.log")"
ok "user alice exists in org-a and TOTP is required (MFA cannot be deferred)"

step "MFA is enforced: password-only login must not produce a token"
R="$(python3 "$ROOT/oidc.py" token "$BASE" org-a e0-app "$CLIENT_SECRET" alice "$USER_PW")"
STATUS="$(printf '%s' "$R" | jq -r '.status')"
TOKEN="$(printf '%s' "$R" | jq -r '.body.access_token // empty')"
if [ "$STATUS" = "200" ] || [ -n "$TOKEN" ]; then
  fail "password-only login returned a token (MFA is not enforced): status=${STATUS}"
fi
grep -qiE 'not fully set up|invalid_grant|invalid credentials' <<<"$(printf '%s' "$R" | jq -r '.body.error_description // .body.error // ""')" \
  || fail "password-only login failed for an unexpected reason: $(printf '%s' "$R" | jq -c '.body')"
ok "password-only login is refused until the second factor is configured (status ${STATUS})"

step "registering a TOTP credential and completing an MFA login"
# Keycloak's admin API has no create-credential endpoint, so the second factor is
# seeded through a realm partial import - the supported configuration path. The
# user is recreated so the import takes the new-user path and definitely imports
# both credentials.
kc delete "users/${USER_ID}" -r org-a >"$ROOT/deluser.log" 2>&1 \
  || fail "cannot recreate the test user for the second factor seed: $(tail -n 3 "$ROOT/deluser.log")"
cat >"$ROOT/import.json" <<JSON
{
  "ifResourceExists": "OVERWRITE",
  "users": [
    {
      "username": "alice",
      "enabled": true,
      "email": "alice@e0.test",
      "emailVerified": true,
      "firstName": "Alice",
      "lastName": "E0",
      "requiredActions": [],
      "credentials": [
        {"type": "password", "value": "${USER_PW}", "temporary": false},
        {"type": "otp", "secretData": "{\"value\":\"${TOTP_SECRET}\",\"device\":\"e0\"}", "credentialData": "{\"subType\":\"totp\",\"digits\":6,\"period\":30,\"algorithm\":\"HmacSHA1\"}"}
      ]
    }
  ]
}
JSON
R="$(python3 "$ROOT/oidc.py" master "$BASE" admin "$ADMIN_PW")"
[ "$(printf '%s' "$R" | jq -r '.status')" = "200" ] || fail "cannot obtain an admin token to seed the second factor: $(printf '%s' "$R" | jq -c '.body')"
IMPORT_TOKEN="$(printf '%s' "$R" | jq -r '.body.access_token')"
R="$(python3 "$ROOT/oidc.py" adminpost "$BASE" "$IMPORT_TOKEN" /admin/realms/org-a/partialImport "$ROOT/import.json")"
STATUS="$(printf '%s' "$R" | jq -r '.status')"
case "$STATUS" in
  200|201|204) ;;
  *) fail "cannot seed the TOTP credential through a realm import: $(printf '%s' "$R" | jq -c '.body')" ;;
esac
USER_ID="$(kc get users -r org-a -q username=alice --fields id --format csv --noquotes 2>/dev/null | tr -d '\r' | head -n 1)"
[ -n "$USER_ID" ] || fail "the imported test user is missing from the realm"
ok "TOTP credential seeded through a realm-configuration import (status ${STATUS})"

TOTP="$(python3 "$ROOT/oidc.py" totp "$TOTP_SECRET")"
R="$(python3 "$ROOT/oidc.py" token "$BASE" org-a e0-app "$CLIENT_SECRET" alice "$USER_PW" "$TOTP")"
STATUS="$(printf '%s' "$R" | jq -r '.status')"
TOKEN="$(printf '%s' "$R" | jq -r '.body.access_token // empty')"
[ "$STATUS" = "200" ] && [ -n "$TOKEN" ] || fail "MFA login with a valid TOTP failed: $(printf '%s' "$R" | jq -c '.body')"
CLAIMS="$(python3 "$ROOT/oidc.py" claims "$TOKEN")"
[ "$(printf '%s' "$CLAIMS" | jq -r '.iss')" = "${BASE}/realms/org-a" ] || fail "access token issuer is not the org-a realm"
[ "$(printf '%s' "$CLAIMS" | jq -r '.azp // .client_id // empty')" = "e0-app" ] || fail "access token was not issued to e0-app"
[ "$(printf '%s' "$CLAIMS" | jq -r '.preferred_username')" = "alice" ] || fail "access token subject is not alice"
ok "MFA login with a valid TOTP succeeds and the token is bound to org-a/e0-app/alice"

WRONG_TOTP="$(python3 "$ROOT/oidc.py" totp "$TOTP_SECRET" 7)"
[ "$WRONG_TOTP" != "$TOTP" ] || WRONG_TOTP="000000"
R="$(python3 "$ROOT/oidc.py" token "$BASE" org-a e0-app "$CLIENT_SECRET" alice "$USER_PW" "$WRONG_TOTP")"
if [ "$(printf '%s' "$R" | jq -r '.status')" = "200" ]; then
  fail "login with an invalid TOTP succeeded"
fi
[ -z "$(printf '%s' "$R" | jq -r '.body.access_token // empty')" ] || fail "login with an invalid TOTP returned a token"
ok "login with an invalid TOTP is refused"

step "realm-per-organization isolation"
R="$(python3 "$ROOT/oidc.py" token "$BASE" org-b e0-app "$CLIENT_SECRET" alice "$USER_PW" "$TOTP")"
if [ "$(printf '%s' "$R" | jq -r '.status')" = "200" ]; then
  fail "an org-a user obtained a token in the org-b realm (realm isolation broken)"
fi
ok "credentials of org-a do not work in the org-b realm (status $(printf '%s' "$R" | jq -r '.status'))"

step "break-glass administration"
R="$(python3 "$ROOT/oidc.py" master "$BASE" admin "$ADMIN_PW")"
[ "$(printf '%s' "$R" | jq -r '.status')" = "200" ] || fail "master-realm admin login failed: $(printf '%s' "$R" | jq -c '.body')"
ADMIN_TOKEN="$(printf '%s' "$R" | jq -r '.body.access_token')"
R="$(python3 "$ROOT/oidc.py" admin "$BASE" "$ADMIN_TOKEN" /admin/realms)"
[ "$(printf '%s' "$R" | jq -r '.status')" = "200" ] || fail "admin API rejected the break-glass token"
printf '%s' "$R" | jq -e '.body | map(.realm) | index("org-a")' >/dev/null \
  || fail "break-glass admin cannot enumerate the organization realms"
ok "break-glass master admin reaches the admin API independently of the organization realms"

step "identity-provider swap is pure realm configuration"
container_file /tmp/idp.json <<JSON
{
  "alias": "corp-oidc",
  "displayName": "Corp OIDC",
  "providerId": "oidc",
  "enabled": true,
  "config": {
    "clientId": "corp",
    "clientSecret": "${CLIENT_SECRET}",
    "authorizationUrl": "https://idp.e0.test/authorize",
    "tokenUrl": "https://idp.e0.test/token",
    "issuer": "https://idp.e0.test",
    "defaultScope": "openid",
    "syncMode": "IMPORT"
  }
}
JSON
kc create identity-provider/instances -r org-a -f /tmp/idp.json >"$ROOT/idp.log" 2>&1 \
  || fail "cannot add an external identity provider to the realm: $(tail -n 3 "$ROOT/idp.log")"
kc get identity-provider/instances -r org-a --fields alias --format csv --noquotes 2>/dev/null | tr -d '\r' | grep -qx corp-oidc \
  || fail "the added identity provider is not listed in the realm"
TOTP="$(python3 "$ROOT/oidc.py" totp "$TOTP_SECRET")"
R="$(python3 "$ROOT/oidc.py" token "$BASE" org-a e0-app "$CLIENT_SECRET" alice "$USER_PW" "$TOTP")"
[ "$(printf '%s' "$R" | jq -r '.status')" = "200" ] || fail "local login stopped working after adding an external identity provider"
kc delete identity-provider/instances/corp-oidc -r org-a >"$ROOT/idp2.log" 2>&1 \
  || fail "cannot remove the external identity provider: $(tail -n 3 "$ROOT/idp2.log")"
if kc get identity-provider/instances/corp-oidc -r org-a >/dev/null 2>&1; then
  fail "the identity provider was not removed"
fi
TOTP="$(python3 "$ROOT/oidc.py" totp "$TOTP_SECRET")"
R="$(python3 "$ROOT/oidc.py" token "$BASE" org-a e0-app "$CLIENT_SECRET" alice "$USER_PW" "$TOTP")"
[ "$(printf '%s' "$R" | jq -r '.status')" = "200" ] || fail "local login stopped working after removing the external identity provider"
ok "an external IdP can be added and removed as realm configuration without rebuilding the realm or breaking local login"

printf 'B-07: PASS: realm-per-org, per-realm OIDC discovery, enforced TOTP, realm isolation, break-glass and IdP swap verified\n'
printf 'B-07: RESIDUAL: the product core has no OIDC client (no go-oidc dependency), so application-side provider independence is NOT executed by this check; it covers the Keycloak side only\n'
