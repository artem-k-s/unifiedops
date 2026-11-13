-- Migration: Add is_primary column to user_organizations
-- Description: Allow users to have a primary organization

-- Add is_primary column
ALTER TABLE user_organizations ADD COLUMN IF NOT EXISTS is_primary BOOLEAN DEFAULT false;

-- Create partial index for performance (only index primary orgs)
CREATE INDEX IF NOT EXISTS idx_user_organizations_primary 
ON user_organizations(user_id, is_primary) 
WHERE is_primary = true;

-- Add constraint: each user can have at most one primary organization
CREATE UNIQUE INDEX IF NOT EXISTS idx_user_organizations_one_primary_per_user
ON user_organizations(user_id)
WHERE is_primary = true;

-- Optional: Set first organization as primary for existing users
UPDATE user_organizations uo1
SET is_primary = true
WHERE id IN (
    SELECT DISTINCT ON (user_id) id
    FROM user_organizations
    ORDER BY user_id, created_at ASC
)
AND NOT EXISTS (
    SELECT 1 FROM user_organizations uo2
    WHERE uo2.user_id = uo1.user_id AND uo2.is_primary = true
);
