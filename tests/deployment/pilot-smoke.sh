#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
export BACKUP_SOURCE=fixture:/test
export PILOT_DIR="$work/runtime" BACKUP_DIR="$work/copies" BACKUP_KEY_FILE="$work/backup.key"
export COMPOSE_PROJECT_NAME="pilot-$(openssl rand -hex 8)"
export UNIFIEDOPS_BIND_ADDRESS=127.0.0.1 UNIFIEDOPS_HTTP_PORT=0 UNIFIEDOPS_GRPC_PORT=0
pilot() { bash go-deployment/ops/pilot.sh "$@"; }
stack() { pilot compose "$@"; }
backup() { bash go-deployment/ops/pilot-backup.sh "$@"; }
sql() { stack exec -T postgres psql -X -U aidevops -d "$1" -v ON_ERROR_STOP=1 -Atqc "$2"; }
reject() { if "$@" >"$work/negative.log" 2>&1; then echo "Unexpected success: $1" >&2; exit 1; fi; }
cleanup() {
    local rc=$?
    docker compose --env-file /dev/null -p "$COMPOSE_PROJECT_NAME" -f go-deployment/docker-compose.production.yml down --volumes || rc=1
    docker image rm "$COMPOSE_PROJECT_NAME-rollback:previous" >/dev/null 2>&1 || true
    rm -rf -- "$work"
    exit "$rc"
}
trap cleanup EXIT
mkdir "$PILOT_DIR" "$BACKUP_DIR"
UNIFIEDOPS_PKI_DIR="$work/pki" bash pki/generate-certs.sh >"$work/pki.log" 2>&1
cp "$work"/pki/{ca/ca.pem,server/server.pem,server/server-key.pem} "$PILOT_DIR"
for f in db-owner db-app; do openssl rand -hex 32 >"$PILOT_DIR/$f"; done
openssl rand -hex 32 >"$BACKUP_KEY_FILE"
chmod 0444 "$PILOT_DIR"/*
chmod 0755 "$PILOT_DIR"
reject stack config -q
chmod 0700 "$PILOT_DIR"
stack config --format json >"$work/config"
jq -e '(.services|keys)==["control-plane","postgres"] and
    (.services.postgres.ports == null) and
    (.services["control-plane"].ports|length==2 and all(.host_ip=="127.0.0.1")) and
    (.services|all(.read_only and .cap_drop==["ALL"] and (.user|startswith("0:")|not)
      and (.privileged!=true) and (.security_opt|index("no-new-privileges:true")!=null)))' "$work/config"
if grep -Fq -e docker.sock -e ca-key.pem -f "$PILOT_DIR/db-app" -f "$PILOT_DIR/db-owner" "$work/config"; then exit 1; fi
if [[ ${1:-} == upgrade ]]; then
    # A real pre-026 schema on a fresh volume, without touching any installed database.
    git show 64327f7e732ea322ff9380df809d256b00fa2851:go-deployment/configs/init-db.sql >"$work/025.sql"
    chmod 0444 "$work/025.sql"
    cat >"$work/old.yml" <<YAML
services:
  postgres:
    volumes:
      - $work/025.sql:/docker-entrypoint-initdb.d/init-db.sql:ro
YAML
    stack -f "$work/old.yml" up -d --wait --build postgres
    sql aidevops "INSERT INTO api_keys(tenant_id, organization_id, name, key_hash)
        SELECT tenant_id,id,'legacy',sha256(gen_random_uuid()::text::bytea) FROM organizations LIMIT 1"
    reject pilot migrate-026
    sql aidevops "SELECT to_regclass('public.revoked_agent_keys') IS NULL" | grep -qx t
    # Only the NAS mount metadata is simulated. GPG, pg_dump, restore and SQL are real.
    mkdir "$work/bin"
    cat >"$work/bin/findmnt" <<'STUB'
#!/usr/bin/env bash
case "$*" in
    "-rn -T $BACKUP_DIR -o SOURCE") echo fixture:/test ;;
    "-rn -T $BACKUP_DIR -o FSTYPE") echo nfs4 ;;
    *) exec /usr/bin/findmnt "$@" ;;
esac
STUB
    chmod 0700 "$work/bin/findmnt"
    PATH="$work/bin:$PATH" pilot migrate-026
    sql aidevops "SELECT count(*) FROM api_keys WHERE name='legacy' AND expires_at IS NULL" | grep -qx 1
    sql aidevops "SELECT to_regclass('public.revoked_agent_keys') IS NOT NULL" | grep -qx t
    backup restore "$BACKUP_DIR"/*.pgdump.gpg recovery_before
    sql recovery_before "SELECT to_regclass('public.revoked_agent_keys') IS NULL" | grep -qx t
    sql recovery_before "SELECT count(*) FROM api_keys WHERE name='legacy'" | grep -qx 1
    echo 'Upgrade 025 to 026 and pre-upgrade recovery: PASS'
    exit 0
fi
stack up -d --wait --build postgres
pilot role
stack up -d --wait --build control-plane
ready() {
    local addr
    addr=$(stack port control-plane 8444)
    curl --noproxy '*' -fsS --retry 10 --retry-connrefused --retry-delay 1 --max-time 10 \
        --cacert "$PILOT_DIR/ca.pem" -o /dev/null "https://$addr/ready"
}
ready
openssl rand -hex 22 | stack run --rm -T --no-deps control-plane bootstrap-admin -username pilot-admin -email pilot@example.test
sql aidevops "SET ROLE unifiedops_app; SELECT count(*) FROM revoked_agent_keys" | grep -qx 0
reject sql aidevops "SET ROLE unifiedops_app; DELETE FROM revoked_agent_keys"
reject sql aidevops "SET ROLE unifiedops_app; UPDATE agents SET enrollment_public_key_sha256=NULL"
reject sql aidevops "SET ROLE unifiedops_app; DELETE FROM audit_log"
reject sql aidevops "SET ROLE unifiedops_app; CREATE ROLE unexpected"
reject pilot migrate-026
sql aidevops "INSERT INTO agents(tenant_id, organization_id, hostname, platform, enrollment_public_key_sha256)
    SELECT tenant_id,id,'retired','linux',repeat('c',64) FROM organizations LIMIT 1;
    SELECT retire_agent_key(tenant_id,organization_id,id,enrollment_public_key_sha256,NULL) FROM agents WHERE hostname='retired'"
sql aidevops "INSERT INTO sessions(user_id, session_token, expires_at)
    SELECT id,gen_random_uuid()::text,now()+interval '1 hour' FROM users WHERE username='pilot-admin'"
sql aidevops 'SELECT count(*) FROM sessions' | grep -qx 1
reject backup backup
chmod 0644 "$BACKUP_KEY_FILE"
reject backup local-check
chmod 0600 "$BACKUP_KEY_FILE"
backup local-check
copies=("$BACKUP_DIR"/*.pgdump.gpg)
archive=${copies[0]}
test "$(stat -c %a "$archive")" = 600
head -c -16 "$archive" >"$work/truncated"
reject backup verify "$work/truncated"
openssl rand -hex 32 >"$work/other"
BACKUP_KEY_FILE="$work/other" reject backup verify "$archive"
reject backup restore "$archive" aidevops
backup restore "$archive" recovery_test
sql recovery_test "SELECT count(*) FROM revoked_agent_keys WHERE spki_sha256=repeat('c',64)" | grep -qx 1
sql recovery_test 'SELECT count(*) FROM sessions' | grep -qx 0
sql recovery_test "SELECT count(*) FROM users WHERE username='pilot-admin'" | grep -qx 1
sql recovery_test "SELECT has_function_privilege('public','public.retire_agent_key(uuid,uuid,uuid,text,text)','EXECUTE')" | grep -qx f
image_id=$(stack images -q control-plane)
docker tag "$image_id" "$COMPOSE_PROJECT_NAME-rollback:previous"
stack stop control-plane
openssl rand -hex 32 >"$work/new"
chmod 0444 "$work/new"
mv -f "$work/new" "$PILOT_DIR/db-app"
pilot role
stack up -d --no-deps --force-recreate control-plane
ready
stack stop control-plane
docker tag "$COMPOSE_PROJECT_NAME-rollback:previous" "$COMPOSE_PROJECT_NAME-control-plane:latest"
stack up -d --no-deps --no-build --pull never --force-recreate control-plane
ready
sql aidevops 'SELECT count(*) FROM revoked_agent_keys' | grep -qx 1
sql aidevops 'SELECT count(*) FROM sessions' | grep -qx 1
echo 'Pilot PostgreSQL 15, least privilege, encrypted restore and credential rotation: PASS'
