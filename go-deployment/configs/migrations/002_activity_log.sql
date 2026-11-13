-- Activity Log для агентов
CREATE TABLE IF NOT EXISTS agent_activity_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    event_type VARCHAR(50) NOT NULL, -- 'registered', 'approved', 'connected', 'disconnected', 'reconnected', 'status_changed'
    event_message TEXT,
    metadata JSONB, -- дополнительные данные
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_agent_activity_log_agent_id ON agent_activity_log(agent_id);
CREATE INDEX idx_agent_activity_log_created_at ON agent_activity_log(created_at DESC);
CREATE INDEX idx_agent_activity_log_event_type ON agent_activity_log(event_type);
