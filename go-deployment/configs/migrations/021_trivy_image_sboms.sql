BEGIN;

CREATE TABLE IF NOT EXISTS trivy_image_sboms (
    asset_id UUID PRIMARY KEY REFERENCES inventory_assets(id) ON DELETE CASCADE,
    image_digest TEXT NOT NULL,
    spec_version TEXT NOT NULL,
    generated_at TIMESTAMPTZ,
    imported_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    imported_by UUID REFERENCES users(id) ON DELETE SET NULL,
    components JSONB NOT NULL CHECK (jsonb_typeof(components) = 'array')
);

COMMIT;
