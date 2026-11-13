-- Migration: Optimize Indexes
-- Composite indexes for common query patterns

-- Services: often filtered by agent_id + status
CREATE INDEX IF NOT EXISTS idx_services_agent_status ON services(agent_id, status);

-- Activity log: compound index for filtering by service
CREATE INDEX IF NOT EXISTS idx_activity_service_time ON activity_log(service_id, executed_at DESC)
WHERE service_id IS NOT NULL;

-- Add function to cleanup old activity logs (30 days retention)
CREATE OR REPLACE FUNCTION cleanup_old_activity_logs()
RETURNS INTEGER AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    DELETE FROM activity_log 
    WHERE executed_at < NOW() - INTERVAL '30 days';
    
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$$ LANGUAGE plpgsql;

-- Comment for documentation
COMMENT ON FUNCTION cleanup_old_activity_logs() IS 'Deletes activity logs older than 30 days. Returns count of deleted rows.';