-- Migration: Add organizations table and link users to organizations
-- Date: 2026-11-13
-- Description: Create organizations table, add foreign key to users, migrate existing data

-- Step 1: Create organizations table (separate from tenants)
CREATE TABLE IF NOT EXISTS organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL,
    description TEXT,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, slug)
);

CREATE INDEX IF NOT EXISTS idx_organizations_tenant_id ON organizations(tenant_id);
CREATE INDEX IF NOT EXISTS idx_organizations_status ON organizations(status);

-- Step 2: Add organization_id to users table
ALTER TABLE users ADD COLUMN IF NOT EXISTS organization_id UUID REFERENCES organizations(id);

CREATE INDEX IF NOT EXISTS idx_users_organization_id ON users(organization_id);

-- Step 3: Insert default organizations for existing tenant
INSERT INTO organizations (tenant_id, name, slug, description, status)
VALUES 
    ('00000000-0000-0000-0000-000000000001', 'Default Organization', 'default-organization', 'Default organization for initial setup', 'active'),
    ('00000000-0000-0000-0000-000000000001', 'Client A', 'client-a', 'Sample client organization A', 'active'),
    ('00000000-0000-0000-0000-000000000001', 'Client B', 'client-b', 'Sample client organization B', 'active'),
    ('00000000-0000-0000-0000-000000000001', 'Client C', 'client-c', 'Sample client organization C', 'active')
ON CONFLICT (tenant_id, slug) DO NOTHING;

-- Step 4: Migrate existing organization text values to organizations table
-- Create organizations from unique values in users.organization
INSERT INTO organizations (tenant_id, name, slug, status)
SELECT DISTINCT 
    u.tenant_id,
    u.organization,
    lower(regexp_replace(u.organization, '[^a-zA-Z0-9]+', '-', 'g')),
    'active'
FROM users u
WHERE u.organization IS NOT NULL 
  AND u.organization != ''
  AND NOT EXISTS (
      SELECT 1 FROM organizations o 
      WHERE o.tenant_id = u.tenant_id 
      AND lower(o.name) = lower(u.organization)
  );

-- Step 5: Link existing users to organizations by matching name
UPDATE users u
SET organization_id = o.id
FROM organizations o
WHERE u.tenant_id = o.tenant_id
  AND u.organization IS NOT NULL
  AND lower(o.name) = lower(u.organization);

-- Step 6: Set default organization for users without organization
UPDATE users u
SET organization_id = o.id
FROM organizations o
WHERE u.organization_id IS NULL
  AND o.tenant_id = u.tenant_id
  AND o.slug = 'default-organization';

-- Step 7: Keep old column for backward compatibility (can be dropped later)
-- ALTER TABLE users DROP COLUMN organization; -- Uncomment after verification

-- Verification queries (for testing):
-- SELECT u.username, u.organization as old_text, o.name as new_org_name 
-- FROM users u 
-- LEFT JOIN organizations o ON u.organization_id = o.id;
