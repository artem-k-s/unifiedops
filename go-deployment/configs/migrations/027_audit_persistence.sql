-- Forward only. Run as the schema owner after a verified backup, then provision
-- runtime access with pilot role. Reject replay and unexpected legacy layouts.
BEGIN;
SET LOCAL search_path = pg_catalog, pg_temp;
SET LOCAL lock_timeout = '10s';
LOCK TABLE public.audit_log IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF current_setting('server_version_num')::int / 10000 <> 15
       OR to_regclass('public.service_restart_requests') IS NULL
       OR to_regclass('public.revoked_agent_keys') IS NULL
       OR to_regprocedure('public.retire_agent_key(uuid,uuid,uuid,text,text)') IS NULL
       OR NOT EXISTS (SELECT FROM pg_trigger WHERE tgrelid='public.agents'::regclass
                      AND tgfoid='public.guard_agent_spki()'::regprocedure
                      AND tgname='guard_agent_spki' AND tgenabled='O')
       OR to_regclass('public.audit_events') IS NOT NULL
       OR to_regclass('public.audit_outbox') IS NOT NULL
       OR NOT EXISTS (SELECT FROM pg_class WHERE oid='public.audit_log'::regclass
                      AND relowner=current_user::regrole AND relkind='r')
       OR (SELECT count(*) FROM pg_constraint WHERE conrelid='public.audit_log'::regclass
           AND contype='f') <> 3
       OR EXISTS (
           SELECT FROM (VALUES ('agent_id','agents','n'), ('tenant_id','tenants','c'),
                               ('user_id','users','n')) AS expected(col, parent, deletion)
           WHERE NOT EXISTS (
               SELECT FROM pg_constraint c
               JOIN pg_attribute a ON a.attrelid=c.conrelid AND c.conkey=ARRAY[a.attnum]
               WHERE c.conrelid='public.audit_log'::regclass AND c.contype='f'
                 AND c.conname='audit_log_' || expected.col || '_fkey'
                 AND a.attname=expected.col AND a.atttypid='uuid'::regtype
                 AND c.confrelid=to_regclass('public.' || expected.parent)
                 AND c.confdeltype::text=expected.deletion))
    THEN
        RAISE EXCEPTION 'Expected PostgreSQL 15 schema 026 with original audit references';
    END IF;
END $$;

ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_agent_id_fkey,
    DROP CONSTRAINT audit_log_tenant_id_fkey,
    DROP CONSTRAINT audit_log_user_id_fkey;
DROP FUNCTION public.cleanup_old_audit_logs(integer);

-- Audit v1. Keep this block identical in init-db.sql and migration 027.
-- Identity is a historical snapshot. No live tenant/user/agent dependencies.
CREATE TABLE public.audit_events (
    schema_version smallint NOT NULL CHECK (schema_version = 1),
    event_id uuid PRIMARY KEY,
    occurred_at timestamptz NOT NULL CHECK (isfinite(occurred_at) AND occurred_at > '0001-01-01 00:00:00+00'),
    correlation_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    actor_type varchar(32) NOT NULL,
    actor_id uuid,
    tenant_id uuid,
    organization_id uuid,
    target_type varchar(50) NOT NULL,
    target_id uuid,
    action varchar(100) NOT NULL,
    result varchar(16) NOT NULL,
    reason_code varchar(64),
    source varchar(32) NOT NULL CHECK (source IN ('web','rest')),
    metadata jsonb NOT NULL CHECK (jsonb_typeof(metadata)='object' AND octet_length(metadata::text)<=256),
    request_id varchar(100),
    persisted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT audit_v4_ids CHECK (
        event_id::text ~ '^.{14}4...-[89ab]' AND correlation_id::text ~ '^.{14}4...-[89ab]'
        AND operation_id::text ~ '^.{14}4...-[89ab]' AND event_id <> correlation_id
        AND event_id <> operation_id AND correlation_id <> operation_id),
    CONSTRAINT audit_identity CHECK (
        NOT (ARRAY[actor_id,tenant_id,organization_id,target_id] @> ARRAY['00000000-0000-0000-0000-000000000000'::uuid])
        AND ((actor_type='user' AND actor_id IS NOT NULL AND tenant_id IS NOT NULL AND target_id IS NOT NULL)
          OR (actor_type='unknown' AND action='auth.login' AND result<>'success'
              AND actor_id IS NULL AND tenant_id IS NULL AND organization_id IS NULL AND target_id IS NULL))),
    CONSTRAINT audit_outcome CHECK (
        (result IN ('attempt','success') AND reason_code IS NULL)
        OR (reason_code IS NOT NULL AND (
            (result='denied' AND (reason_code='forbidden' OR (action='auth.login' AND reason_code='invalid_credentials')))
            OR (result IN ('failed','unknown') AND reason_code='internal_error')))),
    CONSTRAINT audit_action CHECK (
        (action='auth.login' AND target_type='session' AND metadata='{"method":"password"}')
        OR (action='user.role_change' AND target_type='user'
            AND metadata IN ('{"role":"admin"}','{"role":"operator"}','{"role":"viewer"}'))
        OR (action='agent.approve' AND target_type='agent' AND metadata='{}'))
);
CREATE INDEX audit_events_tenant_time ON public.audit_events (tenant_id, occurred_at DESC, event_id);

-- No delivered state or ACK until independent delivery verification exists.
CREATE TABLE public.audit_outbox (
    event_id uuid PRIMARY KEY REFERENCES public.audit_events(event_id) ON DELETE RESTRICT,
    state varchar(16) NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','leased','retry')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT clock_timestamp() CHECK (isfinite(next_attempt_at)),
    lease_id uuid,
    lease_until timestamptz,
    CHECK ((state='leased' AND lease_id IS NOT NULL AND lease_until IS NOT NULL AND isfinite(lease_until))
        OR (state<>'leased' AND lease_id IS NULL AND lease_until IS NULL))
);
CREATE INDEX audit_outbox_schedule ON public.audit_outbox (state, next_attempt_at);

-- Column grants suffice. The invoker can supply only event_id to the queue.
-- A duplicate event fails with 23505; never turn a conflicting retry into success.
CREATE FUNCTION public.enqueue_audit_event() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    INSERT INTO public.audit_outbox(event_id) VALUES (NEW.event_id);
    IF NOT FOUND THEN
        RAISE EXCEPTION 'Missing mandatory audit outbox row';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER enqueue_audit_event AFTER INSERT ON public.audit_events
    FOR EACH ROW EXECUTE FUNCTION public.enqueue_audit_event();
REVOKE ALL ON public.audit_events, public.audit_outbox FROM PUBLIC;
REVOKE ALL ON FUNCTION public.enqueue_audit_event() FROM PUBLIC;
-- End audit v1.
COMMIT;
