BEGIN;

CREATE TABLE IF NOT EXISTS trivy_image_exceptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    asset_id UUID NOT NULL REFERENCES inventory_assets(id) ON DELETE CASCADE,
    finding_key BYTEA NOT NULL CHECK (octet_length(finding_key) = 32),
    vulnerability_id TEXT NOT NULL,
    package TEXT NOT NULL,
    installed_version TEXT NOT NULL,
    class TEXT NOT NULL,
    ecosystem TEXT,
    reason TEXT NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 1000),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TIMESTAMPTZ,
    revoked_by UUID REFERENCES users(id) ON DELETE SET NULL,
    CHECK (expires_at > created_at)
);

CREATE INDEX IF NOT EXISTS idx_trivy_image_exceptions_history
    ON trivy_image_exceptions(asset_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_trivy_image_exceptions_active
    ON trivy_image_exceptions(asset_id, finding_key, expires_at DESC) WHERE revoked_at IS NULL;

COMMIT;
