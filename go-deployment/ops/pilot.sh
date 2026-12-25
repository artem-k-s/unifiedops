#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
: "${PILOT_DIR:?absolute path to private runtime files}" "${COMPOSE_PROJECT_NAME:?explicit Compose project required}"
fail() { echo "$*" >&2; exit 1; }
[[ $PILOT_DIR == /* && ! -L $PILOT_DIR && $(stat -c %u:%a "$PILOT_DIR") == "$UID:700" ]] || fail 'Private directory must be owned by operator, mode 0700'
if [[ ${1:-} != compose ]]; then source ops/pilot-lock.sh; fi
for name in db-owner db-app ca.pem server.pem server-key.pem; do
    file=$PILOT_DIR/$name
    [[ -f $file && ! -L $file && $(stat -c %u:%a "$file") == "$UID:444" ]] || fail "Expected owner-controlled read-only file in private directory: $name"
done
for name in db-owner db-app; do
    [[ $(<"$PILOT_DIR/$name") =~ ^[0-9a-f]{64}$ ]] || fail "Expected 32 random bytes in hex for $name"
done
[[ $(<"$PILOT_DIR/db-owner") != "$(<"$PILOT_DIR/db-app")" ]] || fail 'Use different credentials'
openssl verify -purpose sslserver -CAfile "$PILOT_DIR/ca.pem" "$PILOT_DIR/server.pem" >/dev/null
openssl x509 -in "$PILOT_DIR/server.pem" -pubkey -noout |
    cmp -s - <(openssl pkey -passin pass: -in "$PILOT_DIR/server-key.pem" -pubout) || fail 'Server key mismatch'
UNIFIEDOPS_VERSION=$(<../VERSION)
export UNIFIEDOPS_VERSION
export UNIFIEDOPS_BUILD_TARGET=source
if [[ -f ../release.sha256 ]]; then
    (cd .. && sha256sum --strict -c release.sha256 >&2)
    export UNIFIEDOPS_BUILD_TARGET=packaged
fi
stack=(docker compose --env-file /dev/null -p "$COMPOSE_PROJECT_NAME" -f docker-compose.production.yml)
if [[ -n ${UNIFIEDOPS_BUILD_CA_FILE:-} ]]; then stack+=(-f docker-compose.build-ca.yml); fi
db() { "${stack[@]}" exec -T postgres psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops "$@"; }
stopped() {
    local running
    running=$("${stack[@]}" ps -q control-plane)
    [[ -z $running ]] || fail 'Stop the Control Plane before maintenance'
}
case ${1:-} in
    compose) shift; exec "${stack[@]}" "$@" ;;
    role|rotate-app)
        stopped
        db <ops/pilot-role.sql
        if [[ $1 == rotate-app ]]; then
            new=$(mktemp "$PILOT_DIR/.password.XXXXXXXX")
            trap 'rm -f -- "$new"' EXIT
            openssl rand -hex 32 >"$new"
            chmod 0444 "$new"
            mv -T "$new" "$PILOT_DIR/db-app"
        fi
        # psql hashes locally. No plaintext in SQL, argv or Compose config.
        printf '%s\n%s\n' "$(<"$PILOT_DIR/db-app")" "$(<"$PILOT_DIR/db-app")" | db -c '\password unifiedops_app'
        ;;
    migrate-026)
        stopped
        db -Atqc "SELECT current_setting('server_version_num')::int / 10000 = 15
          AND to_regclass('public.service_restart_requests') IS NOT NULL
          AND to_regclass('public.revoked_agent_keys') IS NULL" | grep -qx t || fail 'Expected PostgreSQL 15 at schema 025'
        bash ops/pilot-backup.sh backup
        stopped
        db <configs/migrations/026_agent_credentials.sql
        ;;
    migrate-027)
        stopped
        migration=configs/migrations/027_audit_persistence.sql
        [[ -s $migration ]] || fail 'Missing migration 027 in this kit'
        db -Atqc "SELECT current_setting('server_version_num')::int / 10000 = 15
          AND to_regclass('public.service_restart_requests') IS NOT NULL
          AND to_regclass('public.revoked_agent_keys') IS NOT NULL
          AND to_regprocedure('public.cleanup_old_audit_logs(integer)') IS NOT NULL
          AND to_regclass('public.audit_events') IS NULL
          AND to_regclass('public.audit_outbox') IS NULL" | grep -qx t ||
            fail 'Expected PostgreSQL 15 at schema 026 (027 already applied or unexpected schema)'
        bash ops/pilot-backup.sh backup
        stopped
        # Both SQL files are standalone transactions. Join at their boundary so
        # a failed role check also rolls back the DDL. Never stream a partial script.
        ddl=$(cat "$migration")
        policy=$(cat ops/pilot-role.sql)
        [[ $ddl == *$'\nCOMMIT;' && $policy == *$'\nBEGIN;\n'* && $policy == *$'\nCOMMIT;' ]] ||
            fail 'Unexpected transaction boundaries'
        db <<<"${ddl%COMMIT;}${policy#*$'\nBEGIN;'}"
        ;;
    migrate-029)
        stopped
        migration=configs/migrations/029_service_restart_delivery.sql
        [[ -s $migration ]] || fail 'Missing migration 029 in this kit'
        # 029 is additive and must follow 027 exactly once: 027 must be applied and
        # the delivery columns must not exist yet.
        db -Atqc "SELECT to_regclass('public.audit_events') IS NOT NULL
          AND to_regclass('public.audit_outbox') IS NOT NULL" | grep -qx t ||
            fail 'Migration 027 is not applied yet: run migrate-027 before migrate-029'
        db -Atqc "SELECT current_setting('server_version_num')::int / 10000 = 15
          AND to_regclass('public.service_restart_requests') IS NOT NULL
          AND NOT EXISTS (SELECT FROM information_schema.columns
              WHERE table_schema = 'public' AND table_name = 'service_restart_requests'
                AND column_name = 'delivered_at')" | grep -qx t ||
            fail 'Migration 029 is already applied, service_restart_requests is missing, or this is not PostgreSQL 15'
        bash ops/pilot-backup.sh backup
        stopped
        db <"$migration"
        ;;
    *) fail 'Usage: pilot.sh compose ... | role | rotate-app | migrate-026 | migrate-027 | migrate-029' ;;
esac
