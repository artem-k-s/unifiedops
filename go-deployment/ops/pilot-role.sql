-- Run as the owner in aidevops, after 027. Never reuse an unrelated cluster role.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='unifiedops_app') THEN
        CREATE ROLE unifiedops_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;
    ELSIF EXISTS (SELECT FROM pg_roles WHERE rolname='unifiedops_app'
        AND (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR NOT rolcanlogin))
        OR EXISTS (SELECT FROM pg_auth_members WHERE member='unifiedops_app'::regrole) THEN
        RAISE EXCEPTION 'unexpected application privileges';
    END IF;
END $$;
GRANT USAGE ON SCHEMA public TO unifiedops_app;
GRANT SELECT ON tenants, agent_commands, revoked_agent_keys TO unifiedops_app;
GRANT SELECT, INSERT ON audit_log TO unifiedops_app;
-- Insert only the wire fields and business request ID. The server stamps persisted_at.
GRANT INSERT(schema_version,event_id,occurred_at,correlation_id,operation_id,
    actor_type,actor_id,tenant_id,organization_id,target_type,target_id,action,
    result,reason_code,source,metadata,request_id) ON audit_events TO unifiedops_app;
-- Only the invoker trigger needs this column. The immediate FK and PK prevent
-- pre-seeding, duplicates and delivery-state changes by the caller.
GRANT INSERT(event_id) ON audit_outbox TO unifiedops_app;
-- Restores using --no-acl omit function ACLs. This is a trigger-only invoker.
REVOKE ALL ON FUNCTION public.enqueue_audit_event() FROM PUBLIC;
GRANT SELECT, INSERT, DELETE, UPDATE(ip_address, status, approved_by, approved_at, last_heartbeat)
    ON agents TO unifiedops_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON users, organizations, user_organizations, api_keys,
    sessions, agent_inventory, inventory_assets, inventory_relationships, trivy_image_scans,
    trivy_image_sboms, trivy_image_exceptions, trivy_host_scans, services, service_restart_requests
    TO unifiedops_app;
-- Fail closed on drift. Do not silently strip grants from other users or objects.
-- Default PUBLIC CONNECT/TEMP and public schema USAGE are expected on PG15.
DO $$
DECLARE
    app oid := 'unifiedops_app'::regrole;
BEGIN
    IF to_regprocedure('public.cleanup_old_audit_logs(integer)') IS NOT NULL
        OR EXISTS (SELECT FROM pg_class WHERE oid IN ('public.audit_log'::regclass,
                   'public.audit_events'::regclass,'public.audit_outbox'::regclass)
                   AND relowner <> current_user::regrole)
        OR NOT EXISTS (SELECT FROM pg_proc p JOIN pg_trigger t ON t.tgfoid=p.oid
                   WHERE p.oid='public.enqueue_audit_event()'::regprocedure
                     AND p.proowner=current_user::regrole AND NOT p.prosecdef
                     AND t.tgrelid='public.audit_events'::regclass AND t.tgenabled='O'
                     AND t.tgtype=5 AND NOT has_function_privilege(app,p.oid,'EXECUTE'))
        OR EXISTS (SELECT FROM pg_shdepend WHERE refclassid='pg_authid'::regclass
               AND refobjid=app AND deptype='o')
        OR has_database_privilege(app, current_database(), 'CREATE')
        OR EXISTS (SELECT FROM pg_namespace WHERE nspname !~ '^pg_' AND nspname <> 'information_schema'
                   AND has_schema_privilege(app, oid, 'CREATE'))
        OR EXISTS (SELECT FROM pg_default_acl d, LATERAL aclexplode(d.defaclacl) a
                   WHERE a.grantee IN (0,app))
        OR EXISTS (SELECT FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
                   WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
                   AND has_function_privilege(app, p.oid, 'EXECUTE')
                   AND (p.prosecdef OR p.prorettype <> 'trigger'::regtype))
    THEN
        RAISE EXCEPTION 'unexpected ownership, schema, function or default privileges';
    END IF;

    IF EXISTS (
        -- Effective object and column grants, including PUBLIC and grant options.
        WITH grants AS (
            SELECT c.oid, c.relname, c.relnamespace, NULL::name AS col, x.*
            FROM pg_class c, LATERAL aclexplode(c.relacl) x
            UNION ALL
            SELECT c.oid, c.relname, c.relnamespace, a.attname, x.*
            FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid,
                 LATERAL aclexplode(a.attacl) x
        )
        SELECT FROM grants g JOIN pg_namespace n ON n.oid=g.relnamespace
        WHERE g.grantee IN (0,app) AND n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
        AND (g.grantee=0 OR g.is_grantable OR n.nspname <> 'public' OR NOT CASE
            WHEN g.relname='audit_events' THEN g.privilege_type='INSERT' AND g.col IS NOT NULL
                AND g.col IN ('schema_version','event_id','occurred_at','correlation_id','operation_id',
                    'actor_type','actor_id','tenant_id','organization_id','target_type','target_id',
                    'action','result','reason_code','source','metadata','request_id')
            WHEN g.relname='audit_outbox' THEN g.privilege_type='INSERT' AND g.col IS NOT NULL AND g.col='event_id'
            WHEN g.col IS NOT NULL THEN g.relname='agents' AND g.privilege_type='UPDATE'
                AND g.col IN ('ip_address','status','approved_by','approved_at','last_heartbeat')
            WHEN g.relname IN ('tenants','agent_commands','revoked_agent_keys') THEN g.privilege_type='SELECT'
            WHEN g.relname='audit_log' THEN g.privilege_type IN ('SELECT','INSERT')
            WHEN g.relname='agents' THEN g.privilege_type IN ('SELECT','INSERT','DELETE')
            WHEN g.relname IN ('users','organizations','user_organizations','api_keys','sessions',
                'agent_inventory','inventory_assets','inventory_relationships','trivy_image_scans',
                'trivy_image_sboms','trivy_image_exceptions','trivy_host_scans','services','service_restart_requests')
                THEN g.privilege_type IN ('SELECT','INSERT','UPDATE','DELETE')
            ELSE false END)
    ) THEN
        RAISE EXCEPTION 'unexpected table or column privileges for application or PUBLIC';
    END IF;
END $$;
COMMIT;
