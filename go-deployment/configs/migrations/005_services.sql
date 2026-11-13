-- Migration 005: Services Discovery & Management
-- Phase 3, Week 5-6

CREATE TABLE services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    display_name VARCHAR(255),
    status VARCHAR(50) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT false,
    description TEXT,
    service_type VARCHAR(50),
    discovered_at TIMESTAMP NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(agent_id, name)
);

CREATE INDEX idx_services_agent_id ON services(agent_id);
CREATE INDEX idx_services_status ON services(status);
CREATE INDEX idx_services_name ON services(name);
CREATE INDEX idx_services_last_seen ON services(last_seen_at DESC);

COMMENT ON TABLE services IS 'Discovered services on agents (systemd, Windows Services, etc)';
COMMENT ON COLUMN services.status IS 'running, stopped, failed, unknown';
COMMENT ON COLUMN services.service_type IS 'systemd, windows-service, docker, etc';
COMMENT ON COLUMN services.last_seen_at IS 'Last time service was seen during discovery scan';