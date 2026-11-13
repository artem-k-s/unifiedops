-- Migration 004: Agent Commands
-- Phase 3, Week 3-4

CREATE TABLE agent_commands (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    command TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    exit_code INT,
    stdout TEXT,
    stderr TEXT,
    error TEXT,
    timeout_seconds INT NOT NULL DEFAULT 30,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    created_by VARCHAR(255) DEFAULT 'system'
);

CREATE INDEX idx_agent_commands_agent_id ON agent_commands(agent_id);
CREATE INDEX idx_agent_commands_status ON agent_commands(status);
CREATE INDEX idx_agent_commands_created_at ON agent_commands(created_at DESC);

COMMENT ON TABLE agent_commands IS 'Queue of commands to execute on agents';
COMMENT ON COLUMN agent_commands.status IS 'pending, running, completed, failed, timeout';
COMMENT ON COLUMN agent_commands.timeout_seconds IS 'Command timeout in seconds (max 300)';