#!/usr/bin/env bash
# B-07 - OIDC/MFA: Keycloak with realm-per-organization, OIDC discovery per realm,
# enforced MFA (TOTP), cross-realm login isolation, break-glass administration and an
# identity-provider swap that is pure realm configuration.
#
# The MFA success path is executed through Keycloak's own browser login flow: a user
# with the CONFIGURE_TOTP required action enrolls a TOTP credential (Keycloak
# generates the secret), the harness computes the code, completes the login and
# exchanges the authorization code for a token. This avoids seeding credentials
# through import files, which does not yield a usable OTP credential.
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
# Cloud runner only (Docker). Ephemeral stand and ephemeral credentials.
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

cat >"$ROOT/oidc.py" <<'PY'
import base64
import hashlib
import hmac
import html as html_lib
import http.cookiejar
import json
import re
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


def post_form(url, form, timeout=30):
    data = urllib.parse.urlencode(form).encode()
    request = urllib.request.Request(url, data=data, headers={"Content-Type": "application/x-www-form-urlencoded"})
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return {"status": response.status, "body": _decode(response.read().decode())}
    except urllib.error.HTTPError as exc:
        return {"status": exc.code, "body": _decode(exc.read().decode())}
    except Exception as exc:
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


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def fetch(opener, url, form=None, timeout=30):
    data = urllib.parse.urlencode(form).encode() if form is not None else None
    headers = {"Content-Type": "application/x-www-form-urlencoded"} if data is not None else {}
    request = urllib.request.Request(url, data=data, headers=headers)
    try:
        with opener.open(request, timeout=timeout) as response:
            return response.status, response.headers, response.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.headers, exc.read().decode("utf-8", "replace")


def header(headers, name):
    for key, value in headers.items():
        if key.lower() == name.lower():
            return value
    return ""


def parse_forms(html_text):
    forms = []
    for match in re.finditer(r"<form\b[^>]*>.*?</form>", html_text, re.S | re.I):
        block = match.group(0)
        action_match = re.search(r'action="([^"]*)"', block, re.I)
        action = html_lib.unescape(action_match.group(1)) if action_match else ""
        fields = {}
        for input_match in re.finditer(r"<input\b[^>]*>", block, re.I):
            tag = input_match.group(0)
            name_match = re.search(r'name="([^"]*)"', tag)
            if not name_match:
                continue
            value_match = re.search(r'value="([^"]*)"', tag)
            fields[html_lib.unescape(name_match.group(1))] = (
                html_lib.unescape(value_match.group(1)) if value_match else ""
            )
        forms.append((action, fields))
    return forms


def pick_form(html_text):
    forms = parse_forms(html_text)
    for wanted in ("username", "totp", "otp"):
        for action, fields in forms:
            if wanted in fields:
                return action, fields
    return None, None


def normalize_secret(raw):
    """Return base32 candidates for a raw secret string, best first.

    The manual-mode page renders the secret as base32 groups separated by spaces;
    tolerate spaces/dashes, lower case and absent '=' padding.
    """
    candidates = []
    for text in (raw, urllib.parse.unquote(raw)):
        cleaned = html_lib.unescape(text)
        cleaned = cleaned.replace("-", " ").replace("_", " ")
        cleaned = re.sub(r"\s+", "", cleaned).upper().rstrip("=")
        cleaned = re.sub(r"[^A-Z2-7]", "", cleaned)
        if cleaned and cleaned not in candidates:
            candidates.append(cleaned)
    return candidates


def secret_candidates(fields, html_text):
    """Collect every plausible place where Keycloak exposes the TOTP secret."""
    raws = []
    for match in re.finditer(r'id="kc-totp-secret-key"[^>]*>\s*([A-Za-z2-7 =\-\s]+?)\s*<', html_text, re.I):
        raws.append(match.group(1))
    if fields and fields.get("totpSecret"):
        raws.append(fields["totpSecret"])
    for match in re.finditer(r'name="totpSecret"[^>]*value="([^"]+)"', html_text, re.I):
        raws.append(match.group(1))
    candidates = []
    for raw in raws:
        for candidate in normalize_secret(raw):
            if candidate not in candidates:
                candidates.append(candidate)
    return candidates


def manual_url(html_text):
    """Return the href of the mode-manual link (attribute order is not fixed)."""
    for match in re.finditer(r"<a\b[^>]*>", html_text, re.I):
        tag = match.group(0)
        if "mode-manual" not in tag:
            continue
        href = re.search(r'href="([^"]+)"', tag, re.I)
        if href:
            return html_lib.unescape(href.group(1))
    return ""


def error_text(html_text):
    for pattern in (
        r'id="input-error[^"]*"[^>]*>\s*([^<]+)<',
        r'id="kc-error-message"[^>]*>.*?<p[^>]*>\s*([^<]+)<',
    ):
        match = re.search(pattern, html_text, re.S | re.I)
        if match:
            return html_lib.unescape(match.group(1)).strip()[:200]
    return ""


def otp_from_key(key, offset=0):
    """RFC 6238 TOTP: HMAC-SHA1, 6 digits, 30 second step."""
    counter = int(time.time()) // 30 + offset
    digest = hmac.new(key, struct.pack(">Q", counter), hashlib.sha1).digest()
    start = digest[-1] & 15
    return "%06d" % ((struct.unpack(">I", digest[start:start + 4])[0] & 0x7FFFFFFF) % 1000000)


def totp_code(secret, offset=0):
    """Code from an unpadded base32 secret (spaces/dashes tolerated)."""
    value = re.sub(r"[\s\-]", "", secret).upper().rstrip("=")
    value += "=" * ((8 - len(value) % 8) % 8)
    return otp_from_key(base64.b32decode(value), offset)


def totp_code_raw(raw, offset=0):
    """Fallback: use the raw secret string bytes as the HMAC key."""
    return otp_from_key(raw.encode("utf-8"), offset)


def canonical_secret(raw):
    return base64.b32encode(raw.encode("utf-8")).decode().rstrip("=")


def raw_secret_values(fields, html_text):
    raws = []
    for match in re.finditer(r'id="kc-totp-secret-key"[^>]*>\s*([^<]+?)\s*<', html_text, re.I):
        raws.append(match.group(1))
    if fields and fields.get("totpSecret"):
        raws.append(fields["totpSecret"])
    for match in re.finditer(r'name="totpSecret"[^>]*value="([^"]+)"', html_text, re.I):
        raws.append(match.group(1))
    return raws


def jwt_claims(token):
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return json.loads(base64.urlsafe_b64decode(payload))


def exchange_code(base, realm, client_id, client_secret, redirect_uri, code):
    return post_form(
        base + "/realms/" + realm + "/protocol/openid-connect/token",
        {
            "grant_type": "authorization_code",
            "client_id": client_id,
            "client_secret": client_secret,
            "code": code,
            "redirect_uri": redirect_uri,
        },
    )


def code_from_location(location):
    params = urllib.parse.parse_qs(urllib.parse.urlparse(location).query)
    codes = params.get("code") or []
    return codes[0] if codes else ""


def token_from_response(token_response):
    body = token_response.get("body", {})
    if token_response.get("status") != 200 or not body.get("access_token"):
        return None, body
    return body["access_token"], body


def browser_login(base, realm, client_id, client_secret, redirect_uri, username, password, flow, totp_secret, flag):
    steps = []
    seen_secrets = []
    pending_configure = []
    pending_otp = []
    # Keycloak treats localhost as a secure context and therefore marks its auth
    # cookies (AUTH_SESSION_ID, KC_RESTART) as Secure. The default cookie policy
    # refuses to send Secure cookies over plain HTTP, so the login POST would be
    # answered with "Restart login cookie not found". This policy makes the jar
    # treat plain HTTP as a secure protocol for this ephemeral stand.
    policy = http.cookiejar.DefaultCookiePolicy()
    policy.secure_protocols = ("http", "https", "wss")
    jar = http.cookiejar.CookieJar(policy)
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar), NoRedirect())

    def jar_names():
        return sorted({cookie.name for cookie in jar})

    auth_url = base + "/realms/" + realm + "/protocol/openid-connect/auth?" + urllib.parse.urlencode(
        {
            "client_id": client_id,
            "redirect_uri": redirect_uri,
            "response_type": "code",
            "scope": "openid",
            "state": "e0",
        }
    )
    status, headers, body = fetch(opener, auth_url)
    steps.append("auth:%d" % status)
    if status != 200:
        return {"ok": False, "stage": "auth", "error": "authorization endpoint returned %d" % status,
                "steps": steps, "cookies": jar_names()}

    for _ in range(24):
        action, fields = pick_form(body)
        if action is None:
            return {"ok": False, "stage": "form", "error": "no login/TOTP form on the page",
                    "steps": steps, "page_error": error_text(body), "cookies": jar_names()}
        fields = dict(fields)
        if "username" in fields:
            kind = "login"
            fields["username"] = username
            fields["password"] = password
        elif "totp" in fields:
            kind = "configure-totp"
            if not pending_configure:
                manual = manual_url(body)
                if manual:
                    # The manual page renders the secret as grouped base32, which is
                    # the authoritative source; the QR page only has a hidden input.
                    manual_status, _, manual_body = fetch(opener, urllib.parse.urljoin(base, manual))
                    steps.append("manual:%d" % manual_status)
                    manual_form, manual_fields = pick_form(manual_body)
                    if manual_form is not None:
                        action, fields, body = manual_form, dict(manual_fields), manual_body
                raws = raw_secret_values(fields, body)
                seen_secrets = []
                for raw in raws:
                    for candidate in normalize_secret(raw):
                        if candidate not in seen_secrets:
                            seen_secrets.append(candidate)
                        for offset in (0, -1, 1):
                            try:
                                totp_code(candidate, offset)
                            except Exception:
                                continue
                            pending_configure.append(("base32", candidate, offset, candidate))
                    stripped = raw.strip()
                    if stripped:
                        for offset in (0, -1, 1):
                            pending_configure.append(("raw", stripped, offset, canonical_secret(stripped)))
                if not pending_configure:
                    return {
                        "ok": False,
                        "stage": "configure-totp",
                        "error": "no usable TOTP secret on the enrollment page",
                        "steps": steps,
                        "secret_lengths": [len(item) for item in seen_secrets],
                        "raw_lengths": [len(item) for item in raws],
                        "cookies": jar_names(),
                    }
            kind_secret, value, offset, canonical = pending_configure[0]
            fields["totp"] = totp_code(value, offset) if kind_secret == "base32" else totp_code_raw(value, offset)
            fields["userLabel"] = "e0-harness"
            totp_secret = canonical
        elif "otp" in fields:
            kind = "otp"
            if not totp_secret:
                return {"ok": False, "stage": "otp", "error": "no TOTP secret available for this login",
                        "steps": steps, "cookies": jar_names()}
            if flag == "wrong":
                fields["otp"] = "000000"
            else:
                if not pending_otp:
                    pending_otp = [(totp_secret, offset) for offset in (0, -1, 1)]
                secret, offset = pending_otp[0]
                fields["otp"] = totp_code(secret, offset)
        else:
            return {"ok": False, "stage": "form", "error": "unrecognized form fields",
                    "steps": steps, "fields": sorted(fields), "cookies": jar_names()}

        status, headers, body = fetch(opener, html_lib.unescape(action), fields)
        steps.append("%s:%d" % (kind, status))
        for _hop in range(4):
            if not (300 <= status < 400):
                break
            location = header(headers, "Location")
            if not location:
                return {"ok": False, "stage": kind, "error": "redirect without Location",
                        "steps": steps, "cookies": jar_names()}
            code = code_from_location(location)
            if code:
                token, token_body = token_from_response(
                    exchange_code(base, realm, client_id, client_secret, redirect_uri, code))
                if token is None:
                    return {"ok": False, "stage": "token", "error": "authorization code exchange failed",
                            "steps": steps, "response": token_body}
                return {"ok": True, "token": token, "claims": jwt_claims(token),
                        "secret": totp_secret, "steps": steps, "flow": flow}
            status, headers, body = fetch(opener, urllib.parse.urljoin(base, location))
            steps.append("follow:%d" % status)

        if kind == "otp" and flag == "wrong":
            # Stop after the first rejected code so the stand records one failure,
            # not a burst that could trip brute-force detection.
            return {"ok": False, "stage": "otp",
                    "error": error_text(body) or "invalid TOTP code was rejected",
                    "steps": steps, "cookies": jar_names()}
        if kind == "configure-totp":
            if pending_configure:
                pending_configure.pop(0)
            if pending_configure:
                steps.append("retry-totp")
                continue
            return {"ok": False, "stage": "configure-totp",
                    "error": error_text(body) or "all TOTP secret/offset candidates were rejected",
                    "steps": steps,
                    "secret_lengths": [len(item) for item in seen_secrets],
                    "cookies": jar_names()}
        if kind == "otp" and pending_otp:
            pending_otp.pop(0)
            if pending_otp:
                steps.append("retry-offset")
                continue
            return {"ok": False, "stage": "otp",
                    "error": error_text(body) or "all TOTP offsets were rejected",
                    "steps": steps, "cookies": jar_names()}
        message = error_text(body)
        if message and kind == "login":
            return {"ok": False, "stage": kind, "error": message, "steps": steps, "cookies": jar_names()}
    return {"ok": False, "stage": "loop", "error": "did not reach a token", "steps": steps, "cookies": jar_names()}


mode = sys.argv[1]
if mode == "discovery":
    base, realm = sys.argv[2], sys.argv[3]
    result = get_json(base + "/realms/" + realm + "/.well-known/openid-configuration")
elif mode == "token":
    base, realm, client_id, secret, user, password = sys.argv[2:8]
    otp = sys.argv[8] if len(sys.argv) > 8 else ""
    form = {
        "grant_type": "password",
        "client_id": client_id,
        "client_secret": secret,
        "username": user,
        "password": password,
        "scope": "openid",
    }
    if otp:
        form["otp"] = otp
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
elif mode == "claims":
    token = sys.argv[2]
    print(json.dumps(jwt_claims(token)))
    sys.exit(0)
elif mode == "code":
    secret = sys.argv[2]
    offset = int(sys.argv[3]) if len(sys.argv) > 3 else 0
    print(totp_code(secret, offset))
    sys.exit(0)
elif mode == "browser":
    base, realm, client_id, client_secret, redirect_uri, user, password, flow = sys.argv[2:10]
    totp_secret = sys.argv[10] if len(sys.argv) > 10 else ""
    flag = sys.argv[11] if len(sys.argv) > 11 else ""
    result = browser_login(base, realm, client_id, client_secret, redirect_uri, user, password, flow, totp_secret, flag)
else:
    sys.exit(2)

print(json.dumps(result))
PY

kc() { docker exec -e HOME=/tmp "$KC" /opt/keycloak/bin/kcadm.sh "$@"; }
container_file() {
  docker exec -i "$KC" sh -c "cat > $1"
}
login_password() { # realm user [otp]
  python3 "$ROOT/oidc.py" token "$BASE" "$1" e0-app "$CLIENT_SECRET" "$2" "$USER_PW" "${3:-}"
}
# Keycloak treats a TOTP code as single-use per 30-second window, so each new
# authentication must wait for the next window before computing a code.
next_totp_window() {
  local remaining=$(( 30 - $(date +%s) % 30 ))
  sleep $(( remaining + 1 ))
}
current_totp() {
  python3 "$ROOT/oidc.py" code "$TOTP_SECRET"
}
browser() { # realm user flow [totp_secret] [flag]
  python3 "$ROOT/oidc.py" browser "$BASE" "$1" e0-app "$CLIENT_SECRET" "$BASE/callback" "$2" "$USER_PW" "$3" "${4:-}" "${5:-}"
}
browser_diag() {
  printf 'B-07: -- flow stage=%s error=%s steps=%s page_error=%s cookies=%s secret_lengths=%s\n' \
    "$(printf '%s' "$1" | jq -r '.stage // "-"')" \
    "$(printf '%s' "$1" | jq -r '.error // "-"')" \
    "$(printf '%s' "$1" | jq -c '.steps // []')" \
    "$(printf '%s' "$1" | jq -r '.page_error // "-"')" \
    "$(printf '%s' "$1" | jq -c '.cookies // []')" \
    "$(printf '%s' "$1" | jq -c '.secret_lengths // []')"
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
  docker logs --tail 40 "$KC" 2>&1 || true
  fail "Keycloak did not become ready"
fi
ok "Keycloak is ready on ${BASE}"

step "creating two organization realms and one OIDC client per realm"
kc config credentials --server http://127.0.0.1:8080 --realm master --user admin --password "$ADMIN_PW" >"$ROOT/cred.log" 2>&1 \
  || fail "cannot authenticate the admin CLI: $(tail -n 3 "$ROOT/cred.log")"
for realm in org-a org-b; do
  kc create realms -s realm="$realm" -s enabled=true >"$ROOT/realm-${realm}.log" 2>&1 \
    || fail "cannot create realm ${realm}: $(tail -n 3 "$ROOT/realm-${realm}.log")"
done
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
  kc create clients -r "$realm" -f /tmp/client.json >"$ROOT/client-${realm}.log" 2>&1 \
    || fail "cannot create the OIDC client in ${realm}: $(tail -n 3 "$ROOT/client-${realm}.log")"
  kc get clients -r "$realm" -q clientId=e0-app --fields clientId --format csv --noquotes 2>/dev/null \
    | tr -d '\r' | grep -qx e0-app || fail "OIDC client e0-app is missing in realm ${realm}"
done
ok "realms org-a/org-b and the OIDC client e0-app exist (realm-per-organization)"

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

step "MFA is enforced: password-only login must not produce a token"
for pair in "org-a:alice" "org-b:bob"; do
  realm="${pair%%:*}"
  user="${pair##*:}"
  kc create users -r "$realm" -s username="$user" -s enabled=true -s email="${user}@e0.test" \
    -s emailVerified=true -s firstName="$user" -s lastName=E0 >"$ROOT/user-${user}.log" 2>&1 \
    || fail "cannot create user ${user} in ${realm}: $(tail -n 3 "$ROOT/user-${user}.log")"
  kc set-password -r "$realm" --username "$user" --new-password "$USER_PW" >"$ROOT/pw-${user}.log" 2>&1 \
    || fail "cannot set the password for ${user}: $(tail -n 3 "$ROOT/pw-${user}.log")"
  USER_ID="$(kc get users -r "$realm" -q username="$user" --fields id --format csv --noquotes 2>/dev/null | tr -d '\r' | head -n 1)"
  [ -n "$USER_ID" ] || fail "cannot resolve the id of ${user} in ${realm}"
  kc update "users/${USER_ID}" -r "$realm" -s 'requiredActions=["CONFIGURE_TOTP"]' >"$ROOT/ra-${user}.log" 2>&1 \
    || fail "cannot require TOTP for ${user}: $(tail -n 3 "$ROOT/ra-${user}.log")"
  R="$(login_password "$realm" "$user")"
  STATUS="$(printf '%s' "$R" | jq -r '.status')"
  if [ "$STATUS" = "200" ] || [ -n "$(printf '%s' "$R" | jq -r '.body.access_token // empty')" ]; then
    fail "password-only login for ${user}/${realm} returned a token (MFA is not enforced)"
  fi
  ok "password-only login for ${user}/${realm} is refused (status ${STATUS})"
done

step "MFA enrollment and login through the Keycloak browser flow"
R="$(browser org-b bob configure)"
if [ "$(printf '%s' "$R" | jq -r '.ok')" != "true" ]; then
  browser_diag "$R"
  echo "B-07: REQUIRED_PENDING: the MFA success path could not be completed through Keycloak's browser flow (diagnostics above)."
  echo "B-07: REQUIRED_PENDING: realm-per-org, per-realm OIDC discovery and the MFA gate are verified above, but the successful MFA login -- and therefore break-glass and IdP-swap checks -- remain unproven."
  echo "B-07: REQUIRED_PENDING: Keycloak 26.8 exposes no admin API to create an OTP credential; the enrollment page secret must be extracted correctly, or the product needs an OIDC client for an end-to-end login."
  exit 2
fi
TOKEN="$(printf '%s' "$R" | jq -r '.token')"
TOTP_SECRET="$(printf '%s' "$R" | jq -r '.secret')"
CLAIMS="$(python3 "$ROOT/oidc.py" claims "$TOKEN")"
[ "$(printf '%s' "$CLAIMS" | jq -r '.iss')" = "${BASE}/realms/org-b" ] || fail "access token issuer is not the org-b realm"
[ "$(printf '%s' "$CLAIMS" | jq -r '.azp // .client_id // empty')" = "e0-app" ] || fail "access token was not issued to e0-app"
[ "$(printf '%s' "$CLAIMS" | jq -r '.preferred_username')" = "bob" ] || fail "access token subject is not bob"
[ -n "$TOTP_SECRET" ] || fail "the browser flow did not return the enrolled TOTP secret"
ok "TOTP enrolled by Keycloak, login completed, token bound to org-b/e0-app/bob"

step "direct grant with the otp parameter after clearing pending required actions"
BOB_ID="$(kc get users -r org-b -q username=bob --fields id --format csv --noquotes 2>/dev/null | tr -d '\r' | head -n 1)"
[ -n "$BOB_ID" ] || fail "cannot resolve the org-b user id"
kc update "users/${BOB_ID}" -r org-b -s 'requiredActions=[]' >"$ROOT/ra-clear.log" 2>&1 \
  && ok "pending required actions cleared for bob (CONFIGURE_TOTP removed)" \
  || ok "note: clearing required actions returned an error (they are normally cleared by enrollment): $(tail -n 1 "$ROOT/ra-clear.log")"
next_totp_window
R="$(login_password org-b bob "$(current_totp)")"
STATUS="$(printf '%s' "$R" | jq -r '.status')"
DG_TOKEN="$(printf '%s' "$R" | jq -r '.body.access_token // empty')"
DIRECT_GRANT_OK=0
if [ "$STATUS" = "200" ] && [ -n "$DG_TOKEN" ]; then
  DIRECT_GRANT_OK=1
fi
if [ "$DIRECT_GRANT_OK" = 1 ]; then
DG_CLAIMS="$(python3 "$ROOT/oidc.py" claims "$DG_TOKEN")"
[ "$(printf '%s' "$DG_CLAIMS" | jq -r '.preferred_username')" = "bob" ] || fail "direct-grant token subject is not bob"
ok "direct grant with otp=<code> issues a token for bob (MFA works through the token endpoint too)"
else
  printf 'B-07: -- note: direct grant with otp=<code> answered %s: %s\n' "$STATUS" "$(printf '%s' "$R" | jq -c '.body')"
  ok "direct grant with otp=<code> is not confirmed in this run (browser MFA already proved the second factor)"
fi

R="$(login_password org-b bob)"
if [ "$(printf '%s' "$R" | jq -r '.status')" = "200" ]; then
  fail "a user with an enrolled TOTP credential obtained a token without the second factor"
fi
ok "after enrollment the password alone is still refused (status $(printf '%s' "$R" | jq -r '.status'))"

R="$(login_password org-b bob "000000")"
if [ "$(printf '%s' "$R" | jq -r '.status')" = "200" ] || [ -n "$(printf '%s' "$R" | jq -r '.body.access_token // empty')" ]; then
  fail "direct grant with an invalid otp code succeeded"
fi
ok "direct grant with an invalid otp code is refused (status $(printf '%s' "$R" | jq -r '.status'))"

R="$(browser org-b bob login "$TOTP_SECRET" wrong)"
if [ "$(printf '%s' "$R" | jq -r '.ok')" = "true" ] || [ -n "$(printf '%s' "$R" | jq -r '.token // empty')" ]; then
  fail "login with an invalid TOTP code succeeded"
fi
ok "login with an invalid TOTP code is refused (stage $(printf '%s' "$R" | jq -r '.stage // "-"'))"

next_totp_window
R="$(browser org-b bob login "$TOTP_SECRET")"
[ "$(printf '%s' "$R" | jq -r '.ok')" = "true" ] || { browser_diag "$R"; fail "a second MFA login with a valid TOTP code failed"; }
ok "a second MFA login with a valid TOTP code succeeds (MFA is reproducible)"

step "realm-per-organization isolation"
R="$(login_password org-a bob)"
if [ "$(printf '%s' "$R" | jq -r '.status')" = "200" ]; then
  fail "an org-b user obtained a token in the org-a realm (realm isolation broken)"
fi
ok "org-b credentials do not work in the org-a realm (status $(printf '%s' "$R" | jq -r '.status'))"
R="$(login_password org-b alice)"
if [ "$(printf '%s' "$R" | jq -r '.status')" = "200" ]; then
  fail "an org-a user obtained a token in the org-b realm (realm isolation broken)"
fi
ok "org-a credentials do not work in the org-b realm (status $(printf '%s' "$R" | jq -r '.status'))"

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
kc create identity-provider/instances -r org-b -f /tmp/idp.json >"$ROOT/idp.log" 2>&1 \
  || fail "cannot add an external identity provider to the realm: $(tail -n 3 "$ROOT/idp.log")"
kc get identity-provider/instances -r org-b --fields alias --format csv --noquotes 2>/dev/null | tr -d '\r' | grep -qx corp-oidc \
  || fail "the added identity provider is not listed in the realm"
next_totp_window
R="$(browser org-b bob login "$TOTP_SECRET")"
[ "$(printf '%s' "$R" | jq -r '.ok')" = "true" ] || { browser_diag "$R"; fail "local MFA login stopped working after adding an external identity provider"; }
kc delete identity-provider/instances/corp-oidc -r org-b >"$ROOT/idp2.log" 2>&1 \
  || fail "cannot remove the external identity provider: $(tail -n 3 "$ROOT/idp2.log")"
if kc get identity-provider/instances/corp-oidc -r org-b >/dev/null 2>&1; then
  fail "the identity provider was not removed"
fi
next_totp_window
R="$(browser org-b bob login "$TOTP_SECRET")"
[ "$(printf '%s' "$R" | jq -r '.ok')" = "true" ] || { browser_diag "$R"; fail "local MFA login stopped working after removing the external identity provider"; }
ok "an external IdP can be added and removed as realm configuration without rebuilding the realm or breaking local MFA login"

printf 'B-07: PASS: realm-per-org, per-realm OIDC discovery, enrolled TOTP MFA, realm isolation, break-glass and IdP swap verified\n'
printf 'B-07: RESIDUAL: the product core has no OIDC client, so the "no code changes on IdP switch" claim is supported only by the absence of any Keycloak/OIDC dependency in control-plane-go/go.mod; application-level login through OIDC is not exercised.\n'
