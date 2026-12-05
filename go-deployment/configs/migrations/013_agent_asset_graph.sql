BEGIN;

CREATE TABLE IF NOT EXISTS inventory_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('host', 'service', 'installed_package')),
    identity_hash BYTEA NOT NULL,
    external_id JSONB NOT NULL,
    name TEXT NOT NULL,
    attributes JSONB NOT NULL,
    observed_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,
    retired_at TIMESTAMPTZ,
    UNIQUE (agent_id, tenant_id, organization_id, provider, kind, identity_hash),
    UNIQUE (id, agent_id, tenant_id, organization_id)
);

CREATE TABLE IF NOT EXISTS inventory_relationships (
    agent_id UUID NOT NULL,
    tenant_id UUID NOT NULL,
    organization_id UUID NOT NULL,
    source_id UUID NOT NULL,
    target_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('hosts_service', 'has_installed_package')),
    PRIMARY KEY (source_id, target_id, kind),
    CHECK (source_id <> target_id),
    FOREIGN KEY (source_id, agent_id, tenant_id, organization_id)
        REFERENCES inventory_assets(id, agent_id, tenant_id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (target_id, agent_id, tenant_id, organization_id)
        REFERENCES inventory_assets(id, agent_id, tenant_id, organization_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_inventory_relationships_scope
    ON inventory_relationships(agent_id, tenant_id, organization_id);
CREATE INDEX IF NOT EXISTS idx_inventory_relationships_target
    ON inventory_relationships(target_id);

CREATE OR REPLACE FUNCTION reconcile_agent_asset_graph()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
DECLARE
    host_id UUID;
    hostname TEXT;
BEGIN
    SELECT a.hostname INTO STRICT hostname FROM public.agents a WHERE a.id = NEW.agent_id;

    -- A new scoped report cannot carry previous organization observations forward.
    UPDATE public.inventory_assets a SET retired_at = NEW.received_at
    WHERE a.agent_id = NEW.agent_id AND a.provider = 'agent' AND a.retired_at IS NULL
      AND (a.tenant_id, a.organization_id) <> (NEW.tenant_id, NEW.organization_id);

    INSERT INTO public.inventory_assets (
        agent_id, tenant_id, organization_id, provider, kind, identity_hash,
        external_id, name, attributes, observed_at, received_at
    )
    VALUES (
        NEW.agent_id, NEW.tenant_id, NEW.organization_id, 'agent', 'host',
        sha256(convert_to(NEW.agent_id::text, 'UTF8')), jsonb_build_array(NEW.agent_id),
        hostname, jsonb_strip_nulls(jsonb_build_object(
            'hardware', NEW.report -> 'hardware', 'operating_system', NEW.report -> 'operating_system'
        )), NEW.collected_at, NEW.received_at
    )
    ON CONFLICT (agent_id, tenant_id, organization_id, provider, kind, identity_hash) DO UPDATE SET
        name = EXCLUDED.name,
        attributes = EXCLUDED.attributes,
        observed_at = EXCLUDED.observed_at,
        received_at = EXCLUDED.received_at,
        retired_at = NULL
    RETURNING id INTO host_id;

    WITH observations AS (
        SELECT 'service' AS kind, jsonb_build_array(item ->> 'type', item ->> 'name') AS external_id, item
        FROM jsonb_array_elements(CASE jsonb_typeof(NEW.report #> '{service_inventory,services}')
            WHEN 'array' THEN NEW.report #> '{service_inventory,services}' ELSE '[]' END) AS entries(item)
        UNION ALL
        SELECT 'installed_package', jsonb_build_array(
            item ->> 'source', item ->> 'name', item ->> 'architecture', item ->> 'version'
        ), item
        FROM jsonb_array_elements(CASE jsonb_typeof(NEW.report #> '{package_inventory,packages}')
            WHEN 'array' THEN NEW.report #> '{package_inventory,packages}' ELSE '[]' END) AS entries(item)
    ), keyed AS MATERIALIZED (
        SELECT DISTINCT ON (kind, identity_hash)
            kind, sha256(convert_to(external_id::text, 'UTF8')) AS identity_hash, external_id, item
        FROM observations
        WHERE COALESCE(btrim(item ->> 'name'), '') <> ''
        ORDER BY kind, identity_hash, item::text
    ), written AS (
        INSERT INTO public.inventory_assets (
            agent_id, tenant_id, organization_id, provider, kind, identity_hash,
            external_id, name, attributes, observed_at, received_at
        )
        SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, 'agent', kind, identity_hash,
            external_id, item ->> 'name', item, NEW.collected_at, NEW.received_at
        FROM keyed
        ON CONFLICT (agent_id, tenant_id, organization_id, provider, kind, identity_hash) DO UPDATE SET
            name = EXCLUDED.name,
            attributes = EXCLUDED.attributes,
            observed_at = EXCLUDED.observed_at,
            received_at = EXCLUDED.received_at,
            retired_at = NULL
        RETURNING id, kind
    ), retired AS (
        UPDATE public.inventory_assets a SET retired_at = NEW.received_at
        WHERE a.agent_id = NEW.agent_id AND a.tenant_id = NEW.tenant_id
          AND a.organization_id = NEW.organization_id AND a.provider = 'agent' AND a.retired_at IS NULL
          AND ((a.kind = 'service' AND jsonb_typeof(NEW.report -> 'service_inventory') = 'object')
            OR (a.kind = 'installed_package' AND jsonb_typeof(NEW.report -> 'package_inventory') = 'object'))
          AND NOT EXISTS (SELECT 1 FROM keyed k WHERE k.kind = a.kind AND k.identity_hash = a.identity_hash)
    )
    INSERT INTO public.inventory_relationships (agent_id, tenant_id, organization_id, source_id, target_id, kind)
    SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, host_id, id,
        CASE kind WHEN 'service' THEN 'hosts_service' ELSE 'has_installed_package' END
    FROM written
    ON CONFLICT DO NOTHING;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS reconcile_agent_asset_graph ON agent_inventory;
CREATE TRIGGER reconcile_agent_asset_graph
AFTER INSERT OR UPDATE OF tenant_id, organization_id, collected_at, report ON agent_inventory
FOR EACH ROW EXECUTE FUNCTION reconcile_agent_asset_graph();

-- Reconcile snapshots that still belong to their agent's current scope.
UPDATE agent_inventory i SET report = i.report
FROM agents a
WHERE a.id = i.agent_id AND a.tenant_id = i.tenant_id AND a.organization_id = i.organization_id;

COMMIT;
