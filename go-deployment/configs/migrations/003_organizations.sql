-- Migration 003: Organizations (Multi-tenancy)
-- Phase 3, Week 1-2

-- Create organizations table
CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Create default organization for existing agents
INSERT INTO organizations (id, name) VALUES 
    ('00000000-0000-0000-0000-000000000000', 'Default Organization');

-- Add organization_id to agents table
ALTER TABLE agents 
    ADD COLUMN organization_id UUID 
    REFERENCES organizations(id) 
    DEFAULT '00000000-0000-0000-0000-000000000000'
    NOT NULL;

-- Create index for faster queries
CREATE INDEX idx_agents_organization_id ON agents(organization_id);

-- Enable Row Level Security on agents
ALTER TABLE agents ENABLE ROW LEVEL SECURITY;

-- Create RLS policy for tenant isolation
-- This policy filters rows based on app.current_organization_id session variable
CREATE POLICY tenant_isolation ON agents
    USING (organization_id = current_setting('app.current_organization_id', true)::UUID);

-- Enable RLS on agent_activity_log
ALTER TABLE agent_activity_log ENABLE ROW LEVEL SECURITY;

-- Create RLS policy for activity log (via agent relationship)
CREATE POLICY tenant_isolation_activity ON agent_activity_log
    USING (agent_id IN (
        SELECT id FROM agents 
        WHERE organization_id = current_setting('app.current_organization_id', true)::UUID
    ));

-- Function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

-- Trigger to auto-update updated_at
CREATE TRIGGER update_organizations_updated_at BEFORE UPDATE ON organizations
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Comments for documentation
COMMENT ON TABLE organizations IS 'Multi-tenant organizations (clients/companies)';
COMMENT ON COLUMN organizations.id IS 'Unique organization identifier';
COMMENT ON COLUMN organizations.name IS 'Organization display name';
COMMENT ON COLUMN agents.organization_id IS 'Foreign key to organizations table';