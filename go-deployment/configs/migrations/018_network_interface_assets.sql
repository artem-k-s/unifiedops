BEGIN;

ALTER TABLE inventory_assets DROP CONSTRAINT inventory_assets_kind_check;
ALTER TABLE inventory_assets ADD CONSTRAINT inventory_assets_kind_check
    CHECK (kind IN ('host', 'service', 'installed_package', 'docker_engine', 'docker_container',
                    'docker_image', 'network_interface'));

ALTER TABLE inventory_relationships DROP CONSTRAINT inventory_relationships_kind_check;
ALTER TABLE inventory_relationships ADD CONSTRAINT inventory_relationships_kind_check
    CHECK (kind IN ('hosts_service', 'has_installed_package', 'has_docker_engine', 'hosts_docker_container',
                    'has_docker_image', 'uses_docker_image', 'has_network_interface'));

CREATE OR REPLACE FUNCTION reconcile_network_asset_graph()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
DECLARE
    host_id UUID;
    network_inventory JSONB := NEW.report -> 'network_inventory';
BEGIN
    IF jsonb_typeof(network_inventory) IS DISTINCT FROM 'object' THEN
        RETURN NEW;
    END IF;

    -- The agent trigger runs first and creates the host in the current scope.
    SELECT a.id INTO STRICT host_id FROM public.inventory_assets a
    WHERE a.agent_id = NEW.agent_id AND a.tenant_id = NEW.tenant_id AND a.organization_id = NEW.organization_id
      AND a.provider = 'agent' AND a.kind = 'host' AND a.retired_at IS NULL;

    WITH observations AS (
        SELECT item ->> 'name' AS name, item AS attributes
        FROM jsonb_array_elements(CASE jsonb_typeof(network_inventory -> 'interfaces')
            WHEN 'array' THEN network_inventory -> 'interfaces' ELSE '[]' END) AS entries(item)
        WHERE jsonb_typeof(item -> 'name') = 'string' AND btrim(item ->> 'name') <> ''
    ), distinct_names AS (
        SELECT DISTINCT ON (name) name, attributes
        FROM observations
        ORDER BY name, attributes::text
    ), keyed AS MATERIALIZED (
        SELECT name, attributes, jsonb_build_array(name) AS external_id,
            sha256(convert_to(jsonb_build_array(name)::text, 'UTF8')) AS identity_hash
        FROM distinct_names
    ), written AS (
        INSERT INTO public.inventory_assets (
            agent_id, tenant_id, organization_id, provider, kind, identity_hash,
            external_id, name, attributes, observed_at, received_at
        )
        SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, 'agent', 'network_interface',
            identity_hash, external_id, name, attributes, NEW.collected_at, NEW.received_at
        FROM keyed
        ON CONFLICT (agent_id, tenant_id, organization_id, provider, kind, identity_hash) DO UPDATE SET
            attributes = EXCLUDED.attributes,
            observed_at = EXCLUDED.observed_at,
            received_at = EXCLUDED.received_at,
            retired_at = NULL
        RETURNING id
    ), retired AS (
        UPDATE public.inventory_assets a SET retired_at = NEW.received_at
        WHERE a.agent_id = NEW.agent_id AND a.tenant_id = NEW.tenant_id AND a.organization_id = NEW.organization_id
          AND a.provider = 'agent' AND a.kind = 'network_interface' AND a.retired_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM keyed k WHERE k.identity_hash = a.identity_hash)
    )
    INSERT INTO public.inventory_relationships (agent_id, tenant_id, organization_id, source_id, target_id, kind)
    SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, host_id, id, 'has_network_interface'
    FROM written
    ON CONFLICT DO NOTHING;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS reconcile_network_asset_graph ON agent_inventory;
CREATE TRIGGER reconcile_network_asset_graph
AFTER INSERT OR UPDATE OF tenant_id, organization_id, collected_at, report ON agent_inventory
FOR EACH ROW EXECUTE FUNCTION reconcile_network_asset_graph();

-- Backfill only snapshots that still belong to their agent's current scope.
UPDATE agent_inventory i SET report = i.report
FROM agents a
WHERE a.id = i.agent_id AND a.tenant_id = i.tenant_id AND a.organization_id = i.organization_id
  AND jsonb_typeof(i.report -> 'network_inventory') = 'object';

COMMIT;
