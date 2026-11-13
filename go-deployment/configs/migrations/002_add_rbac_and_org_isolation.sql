-- Migration: Add RBAC and Organization Isolation
-- Version: 002
-- Description: Add organization_id to agents/api_keys, create user_organizations with roles

-- Step 1: Add organization_id to agents
ALTER TABLE agents ADD COLUMN IF NOT EXISTS organization_id UUID REFERENCES organizations(id);
CREATE INDEX IF NOT EXISTS idx_agents_organization_id ON agents(organization_id);

-- Step 2: Add organization_id to api_keys
ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS organization_id UUID REFERENCES organizations(id);
CREATE INDEX IF NOT EXISTS idx_api_keys_organization_id ON api_keys(organization_id);

-- Step 3: Create user_organizations junction table for many-to-many with roles
CREATE TABLE IF NOT EXISTS user_organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    role VARCHAR(50) NOT NULL DEFAULT 'viewer',
    -- Roles: super_admin, org_admin, org_user, org_viewer
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(user_id, organization_id)
);

CREATE INDEX IF NOT EXISTS idx_user_organizations_user_id ON user_organizations(user_id);
CREATE INDEX IF NOT EXISTS idx_user_organizations_organization_id ON user_organizations(organization_id);
CREATE INDEX IF NOT EXISTS idx_user_organizations_role ON user_organizations(role);

-- Step 4: Migrate existing user organization_id to user_organizations
-- Admin gets super_admin role in Default Organization
INSERT INTO user_organizations (user_id, organization_id, role, status)
SELECT 
    u.id,
    u.organization_id,
    CASE 
        WHEN u.role = 'admin' THEN 'super_admin'
        WHEN u.role = 'user' THEN 'org_user'
        ELSE 'org_viewer'
    END,
    'active'
FROM users u
WHERE u.organization_id IS NOT NULL
ON CONFLICT (user_id, organization_id) DO NOTHING;

-- Step 5: Update existing agents to Default Organization (if null)
UPDATE agents 
SET organization_id = '00000000-0000-0000-0000-000000000011'
WHERE organization_id IS NULL;

-- Step 6: Update existing api_keys to Default Organization (if null)
UPDATE api_keys 
SET organization_id = '00000000-0000-0000-0000-000000000011'
WHERE organization_id IS NULL;

-- Step 7: Add comments
COMMENT ON TABLE user_organizations IS 'Many-to-many relationship between users and organizations with role-based access';
COMMENT ON COLUMN user_organizations.role IS 'User role in organization: super_admin (all access), org_admin (manage org), org_user (standard access), org_viewer (read only)';
COMMENT ON COLUMN agents.organization_id IS 'Organization that owns this agent';
COMMENT ON COLUMN api_keys.organization_id IS 'Organization that owns this API key';

-- Step 8: Create view for user permissions
CREATE OR REPLACE VIEW user_permissions AS
SELECT 
    u.id as user_id,
    u.username,
    u.email,
    u.role as global_role,
    uo.organization_id,
    o.name as organization_name,
    o.slug as organization_slug,
    uo.role as organization_role,
    uo.status as membership_status
FROM users u
LEFT JOIN user_organizations uo ON u.id = uo.user_id
LEFT JOIN organizations o ON uo.organization_id = o.id
WHERE u.status = 'active' AND (uo.status = 'active' OR uo.status IS NULL);

COMMENT ON VIEW user_permissions IS 'Consolidated view of user permissions across organizations';
