BEGIN;

LOCK TABLE audit_log IN ACCESS EXCLUSIVE MODE;

-- Upgrade the audit table from the original init-db.sql. Migration 008 already
-- provides the universal event columns.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_attribute
        WHERE attrelid = 'audit_log'::regclass AND attname = 'result' AND NOT attisdropped
    ) THEN
        ALTER TABLE audit_log RENAME COLUMN result TO status;
        ALTER TABLE audit_log RENAME COLUMN details TO metadata;
        ALTER TABLE audit_log
            ALTER COLUMN resource_id TYPE VARCHAR(255) USING resource_id::text,
            ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE current_setting('TimeZone'),
            ALTER COLUMN action DROP NOT NULL,
            ALTER COLUMN status DROP NOT NULL,
            ADD COLUMN event_type VARCHAR(50),
            ADD COLUMN timestamp TIMESTAMPTZ,
            ADD COLUMN actor VARCHAR(255),
            ADD COLUMN user_agent TEXT,
            ADD COLUMN resource_name VARCHAR(255),
            ADD COLUMN message TEXT,
            ADD COLUMN error_details TEXT,
            ADD COLUMN agent_id UUID REFERENCES agents(id) ON DELETE SET NULL,
            ADD COLUMN request_id VARCHAR(100),
            ADD COLUMN duration_ms INTEGER,
            DROP CONSTRAINT audit_log_tenant_id_fkey,
            DROP CONSTRAINT audit_log_user_id_fkey,
            ADD FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
            ADD FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL;

        UPDATE audit_log l
        SET event_type = 'system_event', timestamp = l.created_at,
            actor = COALESCE((SELECT u.username FROM users u WHERE u.id = l.user_id), 'legacy'),
            tenant_id = COALESCE(l.tenant_id, (SELECT u.tenant_id FROM users u WHERE u.id = l.user_id));

        -- Only associate an old generic resource with an agent of known ownership.
        UPDATE audit_log l SET agent_id = a.id
        FROM agents a
        WHERE l.resource_type = 'agent' AND l.resource_id = a.id::text AND l.tenant_id = a.tenant_id
          AND (l.user_id IS NULL OR EXISTS (
              SELECT 1 FROM users u WHERE u.id = l.user_id AND u.tenant_id = a.tenant_id
          ));

        ALTER TABLE audit_log
            ALTER COLUMN event_type SET NOT NULL,
            ALTER COLUMN timestamp SET NOT NULL,
            ALTER COLUMN timestamp SET DEFAULT NOW(),
            ALTER COLUMN actor SET NOT NULL,
            ADD CONSTRAINT check_event_type CHECK (event_type IN (
                'auth_login', 'auth_logout', 'auth_failed', 'view_page', 'view_data',
                'command_execute', 'service_control', 'config_change',
                'agent_approve', 'agent_reject', 'agent_delete', 'system_event'
            ));
    END IF;
END;
$$;

ALTER TABLE audit_log ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users(id) ON DELETE SET NULL;

-- Agent references from migration 008 supply the tenant for older entries.
UPDATE audit_log l SET tenant_id = a.tenant_id
FROM agents a
WHERE l.agent_id = a.id AND l.tenant_id IS NULL;

-- Copy the two historical journals with their original IDs. Archive the source
-- tables in the same transaction so a retry cannot reimport expired events.
DO $$
BEGIN
    IF to_regclass('agent_activity_log') IS NOT NULL THEN
        LOCK TABLE agent_activity_log IN ACCESS EXCLUSIVE MODE;
        INSERT INTO audit_log (
            id, event_type, timestamp, actor, resource_type, resource_id, action,
            status, message, agent_id, tenant_id, metadata, created_at
        )
        SELECT l.id, CASE WHEN l.event_type = 'approved' THEN 'agent_approve' ELSE 'system_event' END,
            l.created_at, 'system', 'agent', l.agent_id::text,
            CASE l.event_type
                WHEN 'registered' THEN 'register'
                WHEN 'approved' THEN 'approve'
                WHEN 'reconnected' THEN 'reconnect'
                ELSE l.event_type
            END,
            'success', l.event_message, l.agent_id, a.tenant_id, l.metadata, l.created_at
        FROM agent_activity_log l JOIN agents a ON a.id = l.agent_id;
        ALTER TABLE agent_activity_log RENAME TO agent_activity_log_legacy;
    END IF;

    IF to_regclass('activity_log') IS NOT NULL THEN
        LOCK TABLE activity_log IN ACCESS EXCLUSIVE MODE;
        INSERT INTO audit_log (
            id, event_type, timestamp, actor, resource_type, resource_id, resource_name,
            action, status, message, error_details, agent_id, tenant_id, duration_ms, created_at
        )
        SELECT l.id, 'service_control', COALESCE(l.executed_at, l.created_at, NOW()),
            COALESCE(l.executed_by, 'legacy'), 'service', l.service_id::text, l.service_name,
            l.action, l.status, l.message, l.error_details, l.agent_id, a.tenant_id, l.duration_ms,
            COALESCE(l.created_at, l.executed_at, NOW())
        FROM activity_log l JOIN agents a ON a.id = l.agent_id;
        ALTER TABLE activity_log RENAME TO activity_log_legacy;
    END IF;
END;
$$;

CREATE INDEX IF NOT EXISTS idx_audit_timestamp ON audit_log(timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_event_type_time ON audit_log(event_type, timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_actor ON audit_log(actor, timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_agent ON audit_log(agent_id, timestamp DESC) WHERE agent_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_audit_resource ON audit_log(resource_type, resource_id, timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_status ON audit_log(status, timestamp DESC);

CREATE OR REPLACE FUNCTION cleanup_old_audit_logs(retention_days INTEGER DEFAULT 30)
RETURNS INTEGER LANGUAGE plpgsql AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    DELETE FROM audit_log WHERE timestamp < NOW() - make_interval(days => retention_days);
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$$;

COMMIT;
