BEGIN;

ALTER TABLE service_restart_requests
    ADD COLUMN IF NOT EXISTS delivered_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS completed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS outcome TEXT CHECK (outcome IN ('succeeded', 'failed', 'unknown'));

CREATE INDEX IF NOT EXISTS idx_service_restart_delivery
    ON service_restart_requests (tenant_id, organization_id, agent_id, approved_at)
    WHERE approved_at IS NOT NULL AND delivered_at IS NULL;

COMMIT;
