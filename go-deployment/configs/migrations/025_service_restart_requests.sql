BEGIN;

CREATE TABLE IF NOT EXISTS service_restart_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    agent_key_sha256 TEXT NOT NULL CHECK (agent_key_sha256 ~ '^[0-9a-f]{64}$'),
    unit TEXT NOT NULL CHECK (unit ~ '^[A-Za-z0-9][A-Za-z0-9_.:@-]{0,246}\.service$' AND position('@.' in unit) = 0),
    requested_by UUID NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL,
    request_expires_at TIMESTAMPTZ NOT NULL CHECK (request_expires_at > requested_at),
    approved_by UUID,
    approved_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    CHECK (
        (approved_by IS NULL AND approved_at IS NULL AND expires_at IS NULL)
        OR (approved_by IS NOT NULL AND approved_at IS NOT NULL AND expires_at IS NOT NULL
            AND approved_by <> requested_by AND approved_at >= requested_at
            AND approved_at < request_expires_at AND expires_at > approved_at)
    )
);

CREATE INDEX IF NOT EXISTS idx_service_restart_requests_agent
    ON service_restart_requests (tenant_id, agent_id, requested_at DESC);

COMMIT;
