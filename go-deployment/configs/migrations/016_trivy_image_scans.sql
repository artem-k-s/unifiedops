BEGIN;

CREATE TABLE IF NOT EXISTS trivy_image_scans (
    asset_id UUID PRIMARY KEY REFERENCES inventory_assets(id) ON DELETE CASCADE,
    image_digest TEXT NOT NULL,
    scanned_at TIMESTAMPTZ,
    imported_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    imported_by UUID REFERENCES users(id) ON DELETE SET NULL,
    findings JSONB NOT NULL CHECK (jsonb_typeof(findings) = 'array')
);

COMMIT;
