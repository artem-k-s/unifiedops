BEGIN;

ALTER TABLE agents ADD COLUMN IF NOT EXISTS enrollment_public_key_sha256 TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_agents_enrollment_public_key_sha256
    ON agents(enrollment_public_key_sha256);

COMMIT;
