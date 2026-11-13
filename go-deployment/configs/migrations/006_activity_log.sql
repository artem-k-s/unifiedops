-- Migration: Activity Log
-- Phase 3, Week 7

CREATE TABLE activity_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    service_id UUID REFERENCES services(id) ON DELETE SET NULL,
    service_name VARCHAR(255) NOT NULL,
    action VARCHAR(50) NOT NULL, -- 'start', 'stop', 'restart', 'enable', 'disable'
    status VARCHAR(50) NOT NULL, -- 'success', 'failed', 'pending'
    message TEXT,
    executed_by VARCHAR(255), -- username or 'system'
    executed_at TIMESTAMP DEFAULT NOW(),
    duration_ms INTEGER, -- how long the action took
    error_details TEXT,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Index for fast lookups
CREATE INDEX idx_activity_log_agent_id ON activity_log(agent_id);
CREATE INDEX idx_activity_log_service_id ON activity_log(service_id);
CREATE INDEX idx_activity_log_executed_at ON activity_log(executed_at DESC);
CREATE INDEX idx_activity_log_action ON activity_log(action);