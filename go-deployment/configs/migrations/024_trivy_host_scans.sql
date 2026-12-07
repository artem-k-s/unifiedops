BEGIN;

CREATE TABLE IF NOT EXISTS trivy_host_scans (
    asset_id UUID PRIMARY KEY REFERENCES inventory_assets(id) ON DELETE CASCADE,
    os_family TEXT NOT NULL,
    os_version TEXT NOT NULL,
    package_source TEXT NOT NULL CHECK (package_source IN ('apk', 'dpkg', 'rpm')),
    package_count INTEGER NOT NULL CHECK (package_count > 0),
    package_fingerprint BYTEA NOT NULL CHECK (octet_length(package_fingerprint) = 32),
    inventory_observed_at TIMESTAMPTZ NOT NULL,
    scanned_at TIMESTAMPTZ,
    imported_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    imported_by UUID REFERENCES users(id) ON DELETE SET NULL,
    findings JSONB NOT NULL CHECK (jsonb_typeof(findings) = 'array')
);

COMMIT;
