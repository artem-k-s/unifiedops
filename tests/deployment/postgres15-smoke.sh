#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
work_dir=$(mktemp -d)
export UNIFIEDOPS_COMPOSE_PROJECT="unifiedops-smoke-$(basename "$work_dir" | tr '[:upper:]' '[:lower:]' | tr -cd 'a-z0-9')"
export UNIFIEDOPS_PKI_DIR="$work_dir/pki"
export UNIFIEDOPS_DB_PASSWORD
UNIFIEDOPS_DB_PASSWORD=$(openssl rand -hex 32)
export UNIFIEDOPS_HTTP_PORT=0 UNIFIEDOPS_GRPC_PORT=0 UNIFIEDOPS_DB_PORT=0
export UNIFIEDOPS_BIND_ADDRESS=127.0.0.1
export UNIFIEDOPS_ENV_FILE=/dev/null
export UNIFIEDOPS_COMPOSE_FILE="$PWD/go-deployment/docker-compose.yml"
compose=(docker compose --env-file "$UNIFIEDOPS_ENV_FILE" -p "$UNIFIEDOPS_COMPOSE_PROJECT" -f "$UNIFIEDOPS_COMPOSE_FILE")
stack=("${compose[@]}")
if [[ -n ${UNIFIEDOPS_BUILD_CA_FILE:-} ]]; then
    stack+=(-f go-deployment/docker-compose.build-ca.yml)
fi

cleanup() {
    local status=$?
    "${stack[@]}" down --volumes || status=1
    rm -rf -- "$work_dir"
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

psql() {
    local database=$1
    shift
    "${compose[@]}" exec -T postgres psql -X -U aidevops -d "$database" -v ON_ERROR_STOP=1 "$@"
}

expect_sql() {
    local database=$1 expected=$2 query=$3 actual
    actual=$(psql "$database" -Atc "$query")
    if [[ "$actual" != "$expected" ]]; then
        printf '%s: unexpected result: %s\n' "$database" "$actual" >&2
        return 1
    fi
}

git rev-parse HEAD
bash pki/generate-certs.sh > "$work_dir/pki.log" 2>&1
"${stack[@]}" config --quiet
"${stack[@]}" up -d --build --wait --wait-timeout 120
address=$("${compose[@]}" port control-plane 8444)
http_status() {
    curl --noproxy 127.0.0.1 --silent --show-error --max-time 10 \
        --cacert "$UNIFIEDOPS_PKI_DIR/ca/ca.pem" --output /dev/null --write-out '%{http_code}' \
        "https://$address/$1"
}
curl --noproxy 127.0.0.1 --fail --silent --show-error --retry 10 --retry-connrefused \
    --retry-delay 1 --max-time 10 --cacert "$UNIFIEDOPS_PKI_DIR/ca/ca.pem" \
    --output /dev/null "https://$address/ready"
test "$(http_status health)" = 200
test "$(http_status ready)" = 200
test "$(http_status login)" = 200
expect_sql aidevops 15 "SELECT current_setting('server_version_num')::int / 10000"
expect_sql aidevops 'default|Default Organization|default-organization' "SELECT t.slug, o.name, o.slug
    FROM organizations o JOIN tenants t ON t.id = o.tenant_id"
psql aidevops -c "INSERT INTO organizations (tenant_id, name, slug)
    SELECT id, 'Restart smoke fixture', 'restart-smoke' FROM tenants WHERE slug = 'default'"
printf '%s\n' 'Fresh PostgreSQL 15, HTTPS, readiness, login page and default organization: PASS'

# Import the repository snapshot immediately preceding migration 013.
"${compose[@]}" exec -T postgres createdb -U aidevops aidevops_legacy
git show cd59607f0a61dfba01177cc163c0e0398a117ada:go-deployment/configs/init-db.sql | psql aidevops_legacy -f - > "$work_dir/legacy.log"
psql aidevops_legacy -c "INSERT INTO organizations (tenant_id, name, slug)
    SELECT id, 'Upgrade smoke fixture', 'upgrade-smoke' FROM tenants WHERE slug = 'default'"
expect_sql aidevops_legacy t "SELECT to_regclass('public.trivy_host_scans') IS NULL"
psql aidevops_legacy -c "INSERT INTO api_keys (tenant_id, organization_id, key, name)
    SELECT tenant_id, id, gen_random_uuid()::text, 'legacy-no-expiry' FROM organizations WHERE slug='upgrade-smoke'"
for migration in go-deployment/configs/migrations/0{13,14,15,16,17,18,19,20,21,22,23,24,25,26}_*.sql; do
    psql aidevops_legacy -f - < "$migration" > "$work_dir/migration.log" 2>&1 || {
        cat "$work_dir/migration.log" >&2
        exit 1
    }
    printf 'Applied %s\n' "$(basename "$migration")"
done

expect_sql aidevops_legacy t "SELECT to_regclass('public.revoked_agent_keys') IS NOT NULL"
expect_sql aidevops_legacy 1 "SELECT count(*) FROM api_keys WHERE name='legacy-no-expiry' AND expires_at IS NULL"
psql aidevops_legacy -c "INSERT INTO agents (tenant_id, organization_id, hostname, platform, enrollment_public_key_sha256)
    SELECT tenant_id, id, 'rotation-smoke', 'linux', repeat('a',64) FROM organizations WHERE slug='upgrade-smoke';
    SELECT retire_agent_key(tenant_id, organization_id, id, enrollment_public_key_sha256, NULL)
    FROM agents WHERE hostname='rotation-smoke';
    DELETE FROM agents WHERE hostname='rotation-smoke';"
# The previous snapshot already contains revocation data. Never replay 027.
migration027=go-deployment/configs/migrations/027_audit_persistence.sql
psql aidevops_legacy -f - <"$migration027"
if psql aidevops_legacy -f - <"$migration027" >"$work_dir/replay.log" 2>&1; then
    echo 'Repeated migration accepted' >&2
    exit 1
fi
grep -q 'Expected PostgreSQL 15 schema 026' "$work_dir/replay.log"
psql aidevops_legacy -f - <go-deployment/configs/migrations/029_service_restart_delivery.sql \
    >>"$work_dir/migration.log" 2>&1 || {
    cat "$work_dir/migration.log" >&2
    exit 1
}
printf 'Applied %s\n' '029_service_restart_delivery.sql'
psql aidevops_legacy -c "INSERT INTO audit_events(schema_version,event_id,occurred_at,correlation_id,
    operation_id,actor_type,target_type,action,result,reason_code,source,metadata)
    VALUES (1,gen_random_uuid(),now(),gen_random_uuid(),gen_random_uuid(),'unknown',
        'session','auth.login','denied','invalid_credentials','web','{\"method\":\"password\"}')"
archive="$work_dir/upgrade.pgdump"
bash go-deployment/ops/postgres-snapshot.sh backup aidevops_legacy "$archive"
bash go-deployment/ops/postgres-snapshot.sh restore aidevops_recovery "$archive"
printf '%s\n' 'Restarting the isolated PostgreSQL container'
"${compose[@]}" stop postgres
test "$(http_status health)" = 200
test "$(http_status ready)" = 503
"${compose[@]}" up -d --wait --wait-timeout 120 postgres
test "$(http_status ready)" = 200
expect_sql aidevops $'default-organization\nrestart-smoke'     'SELECT slug FROM organizations ORDER BY slug'
printf '%s\n' 'Default and user-created organizations preserved after restart: PASS'

schema_query="SELECT table_name || '.' || column_name || ':' || data_type
    FROM information_schema.columns WHERE table_schema = 'public'
    AND table_name IN ('agent_inventory', 'inventory_assets', 'inventory_relationships',
                       'trivy_host_scans', 'trivy_image_sboms', 'trivy_image_exceptions', 'service_restart_requests', 'revoked_agent_keys')
    ORDER BY table_name, ordinal_position"
for database in aidevops aidevops_legacy aidevops_recovery; do
    expect_sql "$database" f "SELECT has_function_privilege('public','public.retire_agent_key(uuid,uuid,uuid,text,text)','EXECUTE')"
    expect_sql "$database" t "SELECT to_regprocedure('public.cleanup_old_audit_logs(integer)') IS NULL
        AND NOT EXISTS (SELECT FROM pg_constraint WHERE contype='f'
            AND conrelid IN ('audit_log'::regclass,'audit_events'::regclass))"
    # Restore omits ACLs. Reapply the same runtime policy before comparing grants.
    psql "$database" -f - <go-deployment/ops/pilot-role.sql
    {
        "${compose[@]}" exec -T postgres pg_dump -U aidevops -s -d "$database" \
            -t public.audit_log -t public.audit_events -t public.audit_outbox |
            sed -E '/^\\(un)?restrict /d'
        psql "$database" -Atc "SELECT pg_get_functiondef(oid),pg_get_userbyid(proowner),proacl
            FROM pg_proc WHERE oid='public.enqueue_audit_event()'::regprocedure"
    } >"$work_dir/$database.audit"
    if [[ $database == aidevops_legacy ]]; then
        diff -u "$work_dir/aidevops.audit" "$work_dir/$database.audit"
    fi
    psql "$database" -Atc "$schema_query" | sort > "$work_dir/$database.schema"
    grep -q '^trivy_host_scans\.' "$work_dir/$database.schema"
done
# PG15 reparses varchar IN lists with element casts instead of a single
# array cast on restore. Normalize only those casts, retaining every value.
for database in aidevops aidevops_recovery; do
    sed -E "/CHECK /{s/\(ARRAY(\[[^]]*\])\)::text\[\]/ARRAY\1/g;s/\(('[^']*'::character varying)\)::text/\1/g;}" \
        "$work_dir/$database.audit" >"$work_dir/$database.normalized"
done
diff -u "$work_dir/aidevops.normalized" "$work_dir/aidevops_recovery.normalized"
diff -u "$work_dir/aidevops.schema" "$work_dir/aidevops_legacy.schema"
diff -u "$work_dir/aidevops_legacy.schema" "$work_dir/aidevops_recovery.schema"
expect_sql aidevops_recovery 1 "SELECT count(*) FROM organizations WHERE slug = 'upgrade-smoke'"
expect_sql aidevops_recovery 1 "SELECT count(*) FROM audit_events JOIN audit_outbox USING(event_id)
    WHERE actor_type='unknown' AND actor_id IS NULL AND tenant_id IS NULL AND state='pending'"
expect_sql aidevops_recovery 0 'SELECT count(*) FROM sessions'
expect_sql aidevops_recovery 1 "SELECT count(*) FROM revoked_agent_keys WHERE spki_sha256=repeat('a',64)"
psql aidevops_recovery -c "INSERT INTO agents (tenant_id, organization_id, hostname, platform, enrollment_public_key_sha256)
    SELECT tenant_id, id, 'retired-retry', 'linux', repeat('a',64) FROM organizations WHERE slug='upgrade-smoke'"
expect_sql aidevops_recovery 0 "SELECT count(*) FROM agents WHERE hostname='retired-retry'"
printf '%s\n' 'Upgrade 012–029, snapshot, restored fixture and restart: PASS'

export UNIFIEDOPS_GRAFANA_PASSWORD
UNIFIEDOPS_GRAFANA_PASSWORD=$(openssl rand -hex 32)
export UNIFIEDOPS_PROMETHEUS_PORT=0 UNIFIEDOPS_GRAFANA_PORT=0 UNIFIEDOPS_LOKI_PORT=0
export UNIFIEDOPS_OTLP_GRPC_PORT=0 UNIFIEDOPS_OTLP_HTTP_PORT=0
export UNIFIEDOPS_JAEGER_UI_PORT=0 UNIFIEDOPS_JAEGER_HTTP_PORT=0
stack+=(-f go-deployment/docker-compose.monitoring.yml)
"${stack[@]}" config --quiet
"${stack[@]}" up -d --build --wait --wait-timeout 120

monitor_url() {
    local service=$1 port=$2 path=$3
    printf 'http://%s/%s' "$("${stack[@]}" port "$service" "$port")" "$path"
}
monitor_curl=(curl --noproxy 127.0.0.1 --fail --silent --show-error --retry 30
    --retry-all-errors --retry-delay 1 --max-time 5)

printf '%s\n' 'Checking Prometheus'
"${monitor_curl[@]}" "$(monitor_url prometheus 9090 -/ready)" >/dev/null
printf '%s\n' 'Checking Grafana'
"${monitor_curl[@]}" "$(monitor_url grafana 3000 api/health)" | jq -e '.database == "ok"' >/dev/null
printf '%s\n' 'Checking Loki'
"${monitor_curl[@]}" "$(monitor_url loki 3100 ready)" >/dev/null
printf '%s\n' 'Checking Jaeger'
"${monitor_curl[@]}" "$(monitor_url jaeger 16686 api/services)" |
    jq -e 'has("data") and (.data == null or (.data | type == "array")) and ((.errors // []) | length == 0)' >/dev/null

printf '%s\n' 'Sending a synthetic OTLP gauge'
timestamp=$(date +%s%N)
jq -n --arg timestamp "$timestamp" '
    {resourceMetrics: [{scopeMetrics: [{metrics: [{
        name: "unifiedops_deployment_smoke",
        gauge: {dataPoints: [{timeUnixNano: $timestamp, asInt: "42"}]}
    }]}]}]}
' > "$work_dir/otlp-gauge.json"
"${monitor_curl[@]}" --header 'Content-Type: application/json' --data-binary "@$work_dir/otlp-gauge.json" \
    "$(monitor_url otel-collector 4318 v1/metrics)" | jq -e '(.partialSuccess.rejectedDataPoints // "0") == "0"' >/dev/null

prometheus_query="$(monitor_url prometheus 9090 api/v1/query)?query=aidevops_unifiedops_deployment_smoke"
for attempt in {1..30}; do
    if "${monitor_curl[@]}" "$prometheus_query" |
        jq -e 'any(.data.result[]; .value[1] == "42")' >/dev/null; then
        printf '%s\n' 'Monitoring endpoints and OTLP → Prometheus metric: PASS'
        exit 0
    fi
    sleep 1
done
printf '%s\n' 'Prometheus did not return the OTLP smoke metric' >&2
exit 1
