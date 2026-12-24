#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
repo=$PWD
if [[ ${1:-} == archive ]]; then
    cd "${2:?extracted kit required}"
fi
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
    local down=0
    docker compose --env-file /dev/null -p "$COMPOSE_PROJECT_NAME" -f go-deployment/docker-compose.production.yml down --volumes || down=$?
    docker image rm "$COMPOSE_PROJECT_NAME-rollback:previous" >/dev/null 2>&1 || true
    rm -rf -- "$work"
    # Never hide which side failed: the body status and the teardown status differ.
    if (( rc != 0 || down != 0 )); then
        echo "pilot-smoke teardown: body=$rc down=$down" >&2
    fi
    (( rc != 0 )) && exit "$rc"
    exit "$down"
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
# A competing maintenance process has a separate open file description.
(
    exec 8<"$PILOT_DIR"
    flock -n 8
    for cmd in "backup backup" "backup restore" "pilot migrate-026" "pilot migrate-027" "pilot rotate-app" "pilot role"; do
        read -r entry action <<<"$cmd"
        rc=0
        "$entry" "$action" </dev/null >"$work/competing" 2>&1 || rc=$?
        [[ $rc == 75 ]] || { cat "$work/competing"; exit 1; }
    done
)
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
    reject backup age
    PATH="$work/bin:$PATH" pilot migrate-026
    PATH="$work/bin:$PATH" backup age
    read -r stamp name <"$PILOT_DIR/last-backup"
    printf '%s %s\n' "$((stamp-90001))" "$name" >"$PILOT_DIR/last-backup"
    PATH="$work/bin:$PATH" reject backup age
    printf '%s %s\n' "$stamp" "$name" >"$PILOT_DIR/last-backup"
    reject backup age
    sql aidevops "SELECT count(*) FROM api_keys WHERE name='legacy' AND expires_at IS NULL" | grep -qx 1
    sql aidevops "SELECT to_regclass('public.revoked_agent_keys') IS NOT NULL" | grep -qx t
    backup restore "$BACKUP_DIR"/*.pgdump.gpg recovery_before
    sql recovery_before "SELECT to_regclass('public.revoked_agent_keys') IS NULL" | grep -qx t
    sql recovery_before "SELECT count(*) FROM api_keys WHERE name='legacy'" | grep -qx 1
    echo 'Upgrade 025 to 026 and pre-upgrade recovery: PASS'
    # Save the binary representation of the entire legacy row across DDL and deletes.
    sql aidevops "INSERT INTO tenants(name,slug) VALUES ('History','hist');
        INSERT INTO users(tenant_id,username,email,password_hash)
            SELECT id,'fixture','fixture@example.test','disabled' FROM tenants WHERE slug='hist';
        INSERT INTO agents(tenant_id,hostname,platform)
            SELECT id,'hist','linux' FROM tenants WHERE slug='hist';
        INSERT INTO audit_log(actor,event_type,tenant_id,user_id,agent_id,timestamp,metadata)
            SELECT 'history','system_event',t.id,u.id,a.id,'2001-01-01 UTC','{\"legacy\":true}'
            FROM tenants t JOIN users u ON u.tenant_id=t.id JOIN agents a ON a.tenant_id=t.id WHERE t.slug='hist';
        INSERT INTO agents(tenant_id, organization_id, hostname, platform, enrollment_public_key_sha256)
            SELECT tenant_id,id,'retired','linux',repeat('c',64) FROM organizations LIMIT 1;
        SELECT retire_agent_key(tenant_id,organization_id,id,enrollment_public_key_sha256,NULL)
            FROM agents WHERE hostname='retired'"
    history="SELECT encode(record_send(l),'hex') FROM audit_log l WHERE actor='history'"
    before=$(sql aidevops "$history")
    [[ -n $before ]]
    reject pilot migrate-027
    # 029 must refuse to run before 027: audit tables and the 027 schema are its precondition.
    reject pilot migrate-029
    grep -q 'Expected PostgreSQL 15 at schema 027' "$work/negative.log"
    # Deliberate role drift fails after DDL, before commit.
    sql aidevops "CREATE ROLE unifiedops_app LOGIN; GRANT pg_read_all_data TO unifiedops_app"
    PATH="$work/bin:$PATH" reject pilot migrate-027
    grep -q 'unexpected application privileges' "$work/negative.log"
    sql aidevops "SELECT to_regclass('audit_events') IS NULL AND to_regclass('audit_outbox') IS NULL
        AND to_regprocedure('cleanup_old_audit_logs(integer)') IS NOT NULL AND
        (SELECT count(*) FROM pg_constraint WHERE conrelid='audit_log'::regclass AND contype='f')=3" | grep -qx t
    sql aidevops "REVOKE pg_read_all_data FROM unifiedops_app"
    PATH="$work/bin:$PATH" pilot migrate-027
    PATH="$work/bin:$PATH" reject pilot migrate-027
    grep -q 'Expected PostgreSQL 15 at schema 026' "$work/negative.log"
    [[ $(sql aidevops "$history") == "$before" ]]
    for deletion in "agents WHERE hostname='hist'" "users WHERE username='fixture'" "tenants WHERE slug='hist'"; do
        sql aidevops "DELETE FROM $deletion RETURNING 1" | grep -qx 1
        [[ $(sql aidevops "$history") == "$before" ]]
    done
    sql aidevops "SELECT count(*) FROM revoked_agent_keys WHERE spki_sha256=repeat('c',64)" | grep -qx 1
    read -r _ name <"$PILOT_DIR/last-backup"
    backup restore "$BACKUP_DIR/$name" recovery_026
    [[ $(sql recovery_026 "$history") == "$before" ]]
    sql recovery_026 "SELECT to_regclass('audit_events') IS NULL AND to_regclass('revoked_agent_keys') IS NOT NULL" | grep -qx t
    echo 'Upgrade 026 to 027, rollback on role drift, pre-upgrade restore and immutable history: PASS'
    # 029 only adds nullable delivery columns and one partial index. Applied data,
    # the audited history and the revoked-key list must be untouched by it.
    PATH="$work/bin:$PATH" pilot migrate-029
    sql aidevops "SELECT count(*) FROM information_schema.columns
        WHERE table_schema='public' AND table_name='service_restart_requests'
          AND column_name IN ('delivered_at','completed_at','outcome')" | grep -qx 3
    sql aidevops "SELECT to_regclass('public.idx_service_restart_delivery') IS NOT NULL" | grep -qx t
    PATH="$work/bin:$PATH" reject pilot migrate-029
    grep -q 'Expected PostgreSQL 15 at schema 027' "$work/negative.log"
    [[ $(sql aidevops "$history") == "$before" ]]
    sql aidevops "SELECT count(*) FROM revoked_agent_keys WHERE spki_sha256=repeat('c',64)" | grep -qx 1
    echo 'Upgrade 027 to 029 additive delivery columns without touching history: PASS'
    exit 0
fi
stack up -d --wait --build postgres
pilot role
# A previous installation may have acquired extra grants since provisioning.
for grant in 'GRANT DELETE ON revoked_agent_keys TO PUBLIC' \
             'GRANT UPDATE(state) ON audit_outbox TO unifiedops_app' \
             'GRANT INSERT ON audit_events TO unifiedops_app' \
             'GRANT SELECT ON audit_events TO PUBLIC' \
             'GRANT pg_read_all_data TO unifiedops_app' \
             'GRANT UPDATE(enrollment_public_key_sha256) ON agents TO unifiedops_app' \
             'GRANT SELECT ON audit_log TO unifiedops_app WITH GRANT OPTION' \
             'GRANT CREATE ON SCHEMA public TO PUBLIC' \
             'ALTER TABLE revoked_agent_keys OWNER TO unifiedops_app' \
             'GRANT EXECUTE ON FUNCTION retire_agent_key(uuid,uuid,uuid,text,text) TO PUBLIC'; do
    # Roll back fixture DDL even when the policy unexpectedly accepts it.
    { echo 'BEGIN;'; echo "$grant;"; sed '/^BEGIN;$/d;s/^COMMIT;$/ROLLBACK;/' go-deployment/ops/pilot-role.sql; } >"$work/drift.sql"
    reject stack exec -T postgres psql -X -U aidevops -d aidevops -v ON_ERROR_STOP=1 <"$work/drift.sql"
    grep -q 'ERROR:  unexpected' "$work/negative.log" || { cat "$work/negative.log"; exit 1; }
done
# Verify effective permissions, including column grants. No audit read API in 027.
stack exec -T postgres psql -X -U aidevops -d aidevops -v ON_ERROR_STOP=1 <<'SQL'
DO $$
DECLARE
    app oid := 'unifiedops_app'::regrole;
    rel regclass;
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE oid=app AND
               (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication))
       OR EXISTS (SELECT FROM pg_auth_members WHERE member=app)
       OR NOT has_table_privilege(app,'audit_log','SELECT')
       OR NOT has_table_privilege(app,'audit_log','INSERT')
       OR to_regprocedure('public.cleanup_old_audit_logs(integer)') IS NOT NULL
       OR has_function_privilege('public','public.enqueue_audit_event()','EXECUTE')
    THEN RAISE EXCEPTION 'unexpected runtime or cleanup policy'; END IF;
    FOREACH rel IN ARRAY ARRAY['audit_events'::regclass,'audit_log'::regclass,'audit_outbox'::regclass] LOOP
        IF has_table_privilege(app,rel,'UPDATE,DELETE,TRUNCATE,TRIGGER,REFERENCES')
           OR has_any_column_privilege(app,rel,'UPDATE')
           OR has_table_privilege('public',rel,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,TRIGGER,REFERENCES')
           OR (rel <> 'audit_log'::regclass AND has_any_column_privilege(app,rel,'SELECT'))
        THEN RAISE EXCEPTION 'unexpected audit privileges on %', rel; END IF;
    END LOOP;
END $$;
SET ROLE unifiedops_app;
INSERT INTO audit_log(actor,event_type) VALUES ('compat','system_event');
SELECT count(*) FROM audit_log WHERE actor='compat';
INSERT INTO audit_events(schema_version,event_id,occurred_at,correlation_id,operation_id,
    actor_type,actor_id,tenant_id,organization_id,target_type,target_id,action,result,source,metadata,request_id)
VALUES (1,gen_random_uuid(),now(),gen_random_uuid(),gen_random_uuid(),'user',gen_random_uuid(),
    gen_random_uuid(),gen_random_uuid(),'user',gen_random_uuid(),'user.role_change','success','rest',
    '{"role":"viewer"}','business-ref');
RESET ROLE;
-- Negative cases run against the actual constraints. A permission error must not
-- accidentally count as a successful validation test.
DO $$
DECLARE
    row_data audit_events;
    invalid jsonb;
BEGIN
    SELECT * INTO STRICT row_data FROM audit_events WHERE request_id='business-ref';
    FOR invalid IN SELECT value FROM jsonb_array_elements('[
        {"schema_version":2},{"actor_type":"unknown"},{"tenant_id":null},{"actor_id":null},
        {"target_id":null},{"organization_id":"00000000-0000-0000-0000-000000000000"},
        {"result":"denied"},{"result":"unknown","reason_code":"bad"},{"result":"other"},
        {"source":"untrusted"},{"action":"other"},{"target_type":"agent"},
        {"metadata":{"role":"root"}},{"metadata":{"role":"admin","extra":1}},
        {"metadata":{"role":["admin"]}},{"metadata":null},{"metadata":[]},
        {"correlation_id":"00000000-0000-0000-0000-000000000000"}]')
        UNION ALL SELECT jsonb_build_object('metadata',jsonb_build_object('role',repeat('x',257)))
        UNION ALL SELECT jsonb_build_object('operation_id',row_data.correlation_id)
    LOOP
        row_data.event_id := gen_random_uuid();
        BEGIN
            INSERT INTO audit_events SELECT * FROM jsonb_populate_record(row_data,invalid);
            RAISE EXCEPTION 'invalid event accepted';
        EXCEPTION WHEN check_violation OR not_null_violation THEN NULL;
        END;
    END LOOP;
    BEGIN
        INSERT INTO audit_outbox(event_id) VALUES (gen_random_uuid());
        RAISE EXCEPTION 'orphan outbox accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    BEGIN
        DELETE FROM audit_events WHERE request_id='business-ref';
        RAISE EXCEPTION 'referenced event deleted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
END $$;
SQL
deny_sql() {
    reject sql aidevops "SET ROLE unifiedops_app; $1"
    grep -q 'permission denied' "$work/negative.log"
}
for table in audit_log audit_events audit_outbox; do
    deny_sql "DELETE FROM $table"
    deny_sql "TRUNCATE $table"
done
deny_sql "UPDATE audit_log SET actor='changed'"
deny_sql "UPDATE audit_events SET metadata='{}'"
deny_sql "UPDATE audit_outbox SET state='acked'"
deny_sql "INSERT INTO audit_outbox(event_id,state) VALUES(gen_random_uuid(),'acked')"
deny_sql "INSERT INTO audit_events(persisted_at) VALUES(now())"
deny_sql "SELECT * FROM audit_events"
deny_sql "SELECT * FROM audit_outbox"
reject sql aidevops 'SELECT cleanup_old_audit_logs(0)'
reject sql aidevops 'SET ROLE unifiedops_app; SELECT cleanup_old_audit_logs(0)'

# Identical and conflicting duplicates must both surface as 23505 at this layer.
append="INSERT INTO audit_events(schema_version,event_id,occurred_at,correlation_id,operation_id,
    actor_type,target_type,action,result,reason_code,source,metadata)
    VALUES(1,'11111111-1111-4111-8111-111111111111','2026-01-01 UTC',
    '22222222-2222-4222-8222-222222222222','33333333-3333-4333-8333-333333333333',
    'unknown','session','auth.login','denied','invalid_credentials','web','{\"method\":\"password\"}')"
# Outbox failure rolls back the event, even when supplied by the normal runtime.
sql aidevops 'ALTER TABLE audit_outbox ADD CONSTRAINT inject_failure CHECK(false) NOT VALID'
reject sql aidevops "SET ROLE unifiedops_app; $append"
grep -q 'inject_failure' "$work/negative.log"
sql aidevops 'ALTER TABLE audit_outbox DROP CONSTRAINT inject_failure'
sql aidevops 'SELECT (SELECT count(*) FROM audit_events)=1 AND (SELECT count(*) FROM audit_outbox)=1' | grep -qx t
sql aidevops "BEGIN; SET ROLE unifiedops_app; $append; ROLLBACK"
sql aidevops "SET ROLE unifiedops_app; $append" >"$work/one" 2>&1 &
first=$!
sql aidevops "SET ROLE unifiedops_app; $append" >"$work/two" 2>&1 &
second=$!
won=0
if wait "$first"; then won=$((won+1)); fi
if wait "$second"; then won=$((won+1)); fi
[[ $won == 1 ]]
grep -q 'duplicate key.*audit_events_pkey' "$work/one" "$work/two"
reject sql aidevops "SET ROLE unifiedops_app; ${append/invalid_credentials/forbidden}"
grep -q 'duplicate key.*audit_events_pkey' "$work/negative.log"
audit_snapshot="SELECT encode(record_send(e),'hex'),encode(record_send(o),'hex')
    FROM audit_events e JOIN audit_outbox o USING(event_id) ORDER BY e.event_id"
snapshot=$(sql aidevops "$audit_snapshot")
sql aidevops "SELECT count(*) FROM audit_events JOIN audit_outbox USING(event_id)
    WHERE state='pending' AND attempts=0 AND lease_id IS NULL" | grep -qx 2
echo 'Audit v1 constraints, effective privileges, atomic enqueue and concurrent duplicates: PASS'
stack up -d --wait --build control-plane
ready() {
    local addr
    addr=$(stack port control-plane 8444)
    curl --noproxy '*' -fsS --retry 10 --retry-connrefused --retry-delay 1 --max-time 10 \
        --cacert "$PILOT_DIR/ca.pem" -o /dev/null "https://$addr/ready"
}
ready
reject pilot migrate-027
grep -q "Stop the Control Plane" "$work/negative.log"
stack exec -T control-plane ./control-plane check-ready
reject stack exec -T -e TLS_CA_FILE=/etc/ssl/certs/ca-certificates.crt control-plane ./control-plane check-ready
openssl rand -hex 22 >"$work/admin"
stack run --rm -T --no-deps control-plane bootstrap-admin -username pilot-admin -email pilot@example.test <"$work/admin"
exercise() {
    local web rpc
    web=$(stack port control-plane 8444)
    rpc=$(stack port control-plane 9444)
    PILOT_E2E_DIR="$work" PILOT_E2E_WEB="$web" PILOT_E2E_GRPC="$rpc" \
        go -C "$repo/control-plane-go" test -count=1 -v ./tests/pilot
    sql aidevops "SELECT count(*) FROM agents a JOIN audit_log l ON l.agent_id=a.id
        JOIN organizations o ON o.id=a.organization_id AND o.tenant_id=l.tenant_id
        WHERE o.slug='pilot-check' AND a.hostname='pilot-e2e' AND a.last_heartbeat IS NOT NULL
        AND l.event_type='agent_approve' AND l.actor='pilot-admin' AND l.status='success'" | grep -qx 1
    sql aidevops "SELECT EXISTS(SELECT FROM pg_stat_activity WHERE usename='unifiedops_app')" | grep -qx t
}
exercise
sql aidevops "SET ROLE unifiedops_app; SELECT count(*) FROM revoked_agent_keys" | grep -qx 0
reject sql aidevops "SET ROLE unifiedops_app; DELETE FROM revoked_agent_keys"
reject sql aidevops "SET ROLE unifiedops_app; UPDATE agents SET enrollment_public_key_sha256=NULL"
reject sql aidevops "SET ROLE unifiedops_app; DELETE FROM audit_log"
reject sql aidevops "SET ROLE unifiedops_app; CREATE ROLE unexpected"
reject pilot migrate-026
sql aidevops "INSERT INTO agents(tenant_id, organization_id, hostname, platform, enrollment_public_key_sha256)
    SELECT tenant_id,id,'retired','linux',repeat('c',64) FROM organizations LIMIT 1;
    SELECT retire_agent_key(tenant_id,organization_id,id,enrollment_public_key_sha256,NULL) FROM agents WHERE hostname='retired'"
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
[[ $(sql recovery_test "$audit_snapshot") == "$snapshot" ]]
sql recovery_test "SELECT count(*) FROM revoked_agent_keys WHERE spki_sha256=repeat('c',64)" | grep -qx 1
sql recovery_test 'SELECT count(*) FROM sessions' | grep -qx 0
sql recovery_test "SELECT count(*) FROM users WHERE username='pilot-admin'" | grep -qx 1
sql recovery_test "SELECT has_function_privilege('public','public.retire_agent_key(uuid,uuid,uuid,text,text)','EXECUTE')" | grep -qx f
# Build the previous merged application with the same packaging and a separate
# probe from this release. The old server predates the check-ready subcommand.
mkdir "$work/old" "$work/context"
git -C "$repo" archive ba8af50def1f0f22e6bf2ef80b3189c618787ac3 control-plane-go | tar -x -C "$work/old"
CGO_ENABLED=0 go -C "$work/old/control-plane-go" build -mod=readonly -o "$work/context/server" ./cmd/server
cat >"$work/context/Dockerfile" <<EOF
FROM $COMPOSE_PROJECT_NAME-control-plane:latest AS current
FROM current
COPY --from=current /app/control-plane /app/probe
COPY --chmod=0555 server /app/control-plane
EOF
docker build -t "$COMPOSE_PROJECT_NAME-rollback:previous" "$work/context"
cat >"$work/previous.yml" <<EOF
services:
  control-plane:
    image: $COMPOSE_PROJECT_NAME-rollback:previous
    healthcheck:
      test: ["CMD", "./probe", "check-ready"]
EOF
binary_hash() { stack exec -T control-plane sha256sum /app/control-plane | cut -d' ' -f1; }
current=$(binary_hash)
stack stop control-plane
pilot rotate-app
stack -f "$work/previous.yml" up -d --wait --no-deps --no-build --pull never --force-recreate control-plane
previous=$(binary_hash)
[[ $previous != "$current" ]]
exercise
stack up -d --wait --no-deps --no-build --pull never --force-recreate control-plane
[[ $(binary_hash) == "$current" ]]
exercise
sql aidevops 'SELECT count(*) FROM revoked_agent_keys' | grep -qx 1
echo 'Pilot PostgreSQL 15, least privilege, encrypted restore, rotation and cross-version rollback: PASS'
