-- Migration: Universal Audit Log
-- Create universal append-only audit log for ALL system events

-- Step 1: Backup existing activity_log data
CREATE TEMP TABLE activity_log_backup AS
SELECT * FROM activity_log;

-- Step 2: Drop old table
DROP TABLE IF EXISTS activity_log CASCADE;

-- Step 3: Create new universal audit_log table
CREATE TABLE audit_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Event metadata
    event_type VARCHAR(50) NOT NULL,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Actor (who did it)
    actor VARCHAR(255) NOT NULL,  -- username, "system", agent_id
    ip_address INET,
    user_agent TEXT,
    
    -- Resource (what was affected)
    resource_type VARCHAR(50),    -- agent, service, config, command, user
    resource_id VARCHAR(255),
    resource_name VARCHAR(255),
    
    -- Action details
    action VARCHAR(100),          -- start, stop, restart, create, update, delete, view, execute
    status VARCHAR(50),           -- success, failed, pending
    message TEXT,
    error_details TEXT,
    
    -- Context
    agent_id UUID,                -- which agent was involved
    tenant_id UUID,
    request_id VARCHAR(100),      -- for request tracing
    
    -- Metadata
    duration_ms INTEGER,
    metadata JSONB,               -- flexible storage for extra data
    
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Foreign keys
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE SET NULL,
    FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    
    -- Constraint for event types
    CONSTRAINT check_event_type CHECK (
        event_type IN (
            'auth_login', 'auth_logout', 'auth_failed',
            'view_page', 'view_data',
            'command_execute',
            'service_control',
            'config_change',
            'agent_approve', 'agent_reject', 'agent_delete',
            'system_event'
        )
    )
);

-- Step 4: Migrate old data
INSERT INTO audit_log (
    event_type, timestamp, actor, agent_id,
    resource_type, resource_id, resource_name,
    action, status, message, error_details, duration_ms
)
SELECT 
    'service_control' as event_type,
    executed_at as timestamp,
    executed_by as actor,
    agent_id,
    'service' as resource_type,
    service_id::TEXT as resource_id,
    service_name as resource_name,
    action,
    status,
    message,
    error_details,
    duration_ms
FROM activity_log_backup;

-- Step 5: Create optimized indexes
CREATE INDEX idx_audit_timestamp ON audit_log(timestamp DESC);
CREATE INDEX idx_audit_event_type_time ON audit_log(event_type, timestamp DESC);
CREATE INDEX idx_audit_actor ON audit_log(actor, timestamp DESC);
CREATE INDEX idx_audit_agent ON audit_log(agent_id, timestamp DESC) WHERE agent_id IS NOT NULL;
CREATE INDEX idx_audit_resource ON audit_log(resource_type, resource_id, timestamp DESC);
CREATE INDEX idx_audit_status ON audit_log(status, timestamp DESC);

-- Step 6: Create cleanup function
CREATE OR REPLACE FUNCTION cleanup_old_audit_logs(retention_days INTEGER DEFAULT 30)
RETURNS INTEGER AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    DELETE FROM audit_log 
    WHERE timestamp < NOW() - (retention_days || ' days')::INTERVAL;
    
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$$ LANGUAGE plpgsql;

-- Step 7: Comments for documentation
COMMENT ON TABLE audit_log IS 'Universal append-only audit log for all system events';
COMMENT ON COLUMN audit_log.event_type IS 'Type of event: auth_*, view_*, command_*, service_*, config_*, agent_*, system_*';
COMMENT ON COLUMN audit_log.resource_type IS 'Type of resource: agent, service, config, command, user';
COMMENT ON COLUMN audit_log.resource_id IS 'ID of the affected resource';
COMMENT ON COLUMN audit_log.actor IS 'Who performed the action (username, system, or agent ID)';
COMMENT ON COLUMN audit_log.ip_address IS 'IP address of the client';
COMMENT ON COLUMN audit_log.user_agent IS 'Browser or client user agent';
COMMENT ON COLUMN audit_log.request_id IS 'Unique request ID for tracing';
COMMENT ON COLUMN audit_log.metadata IS 'Flexible JSONB field for event-specific data';
COMMENT ON FUNCTION cleanup_old_audit_logs IS 'Deletes audit logs older than specified retention period (default 30 days)';

-- Step 8: Log migration
INSERT INTO audit_log (event_type, actor, action, status, message)
VALUES ('system_event', 'system', 'migrate', 'success', 'Migrated activity_log to universal audit_log');