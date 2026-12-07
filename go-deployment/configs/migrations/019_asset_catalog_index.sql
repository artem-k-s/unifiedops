BEGIN;

CREATE INDEX IF NOT EXISTS idx_inventory_assets_active_catalog
    ON inventory_assets(tenant_id, observed_at DESC, id DESC) WHERE retired_at IS NULL;

COMMIT;
