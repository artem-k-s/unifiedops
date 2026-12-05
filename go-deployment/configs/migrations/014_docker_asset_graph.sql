BEGIN;

ALTER TABLE inventory_assets DROP CONSTRAINT inventory_assets_kind_check;
ALTER TABLE inventory_assets ADD CONSTRAINT inventory_assets_kind_check
    CHECK (kind IN ('host', 'service', 'installed_package', 'docker_engine', 'docker_container', 'docker_image'));

ALTER TABLE inventory_relationships DROP CONSTRAINT inventory_relationships_kind_check;
ALTER TABLE inventory_relationships ADD CONSTRAINT inventory_relationships_kind_check
    CHECK (kind IN ('hosts_service', 'has_installed_package', 'has_docker_engine',
                    'hosts_docker_container', 'has_docker_image', 'uses_docker_image'));

CREATE OR REPLACE FUNCTION reconcile_docker_asset_graph()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
DECLARE
    host_id UUID;
    docker_inventory JSONB := NEW.report -> 'docker_inventory';
BEGIN
    UPDATE public.inventory_assets a SET retired_at = NEW.received_at
    WHERE a.agent_id = NEW.agent_id AND a.provider = 'docker' AND a.retired_at IS NULL
      AND (a.tenant_id, a.organization_id) <> (NEW.tenant_id, NEW.organization_id);

    IF jsonb_typeof(docker_inventory) IS DISTINCT FROM 'object' THEN
        RETURN NEW;
    END IF;

    -- PostgreSQL runs triggers of the same kind in name order. The agent
    -- reconciler has already created or refreshed the scoped host asset.
    SELECT a.id INTO STRICT host_id FROM public.inventory_assets a
    WHERE a.agent_id = NEW.agent_id AND a.tenant_id = NEW.tenant_id AND a.organization_id = NEW.organization_id
      AND a.provider = 'agent' AND a.kind = 'host' AND a.retired_at IS NULL;

    WITH observations AS (
        SELECT 'docker_engine' AS kind, jsonb_build_array('local') AS external_id, 'Docker Engine' AS name,
            COALESCE(docker_inventory -> 'engine', '{}'::jsonb) AS attributes
        UNION ALL
        SELECT 'docker_container', jsonb_build_array(item ->> 'id'),
            COALESCE(NULLIF(item #>> '{names,0}', ''), item ->> 'id'), item
        FROM jsonb_array_elements(CASE jsonb_typeof(docker_inventory -> 'containers')
            WHEN 'array' THEN docker_inventory -> 'containers' ELSE '[]' END) AS entries(item)
        WHERE COALESCE(btrim(item ->> 'id'), '') <> ''
        UNION ALL
        SELECT 'docker_image', jsonb_build_array(item ->> 'id'),
            COALESCE(NULLIF(item #>> '{repo_tags,0}', ''), NULLIF(item #>> '{repo_digests,0}', ''), item ->> 'id'), item
        FROM jsonb_array_elements(CASE jsonb_typeof(docker_inventory -> 'images')
            WHEN 'array' THEN docker_inventory -> 'images' ELSE '[]' END) AS entries(item)
        WHERE COALESCE(btrim(item ->> 'id'), '') <> ''
    ), keyed AS MATERIALIZED (
        SELECT DISTINCT ON (kind, identity_hash)
            kind, sha256(convert_to(external_id::text, 'UTF8')) AS identity_hash, external_id, name, attributes
        FROM observations
        ORDER BY kind, identity_hash, attributes::text
    ), written AS (
        INSERT INTO public.inventory_assets (
            agent_id, tenant_id, organization_id, provider, kind, identity_hash,
            external_id, name, attributes, observed_at, received_at
        )
        SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, 'docker', kind, identity_hash,
            external_id, name, attributes, NEW.collected_at, NEW.received_at
        FROM keyed
        ON CONFLICT (agent_id, tenant_id, organization_id, provider, kind, identity_hash) DO UPDATE SET
            name = EXCLUDED.name,
            attributes = EXCLUDED.attributes,
            observed_at = EXCLUDED.observed_at,
            received_at = EXCLUDED.received_at,
            retired_at = NULL
        RETURNING id, kind, external_id, attributes
    ), retired AS (
        UPDATE public.inventory_assets a SET retired_at = NEW.received_at
        WHERE a.agent_id = NEW.agent_id AND a.tenant_id = NEW.tenant_id
          AND a.organization_id = NEW.organization_id AND a.provider = 'docker' AND a.retired_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM keyed k WHERE k.kind = a.kind AND k.identity_hash = a.identity_hash)
    ), links AS MATERIALIZED (
        SELECT host_id AS source_id, engine.id AS target_id, 'has_docker_engine' AS kind
        FROM written engine WHERE engine.kind = 'docker_engine'
        UNION ALL
        SELECT engine.id, item.id,
            CASE item.kind WHEN 'docker_container' THEN 'hosts_docker_container' ELSE 'has_docker_image' END
        FROM written engine CROSS JOIN written item
        WHERE engine.kind = 'docker_engine' AND item.kind IN ('docker_container', 'docker_image')
        UNION ALL
        SELECT c.id, i.id, 'uses_docker_image'
        FROM written c JOIN written i ON i.external_id = jsonb_build_array(c.attributes ->> 'image_id')
        WHERE c.kind = 'docker_container' AND i.kind = 'docker_image'
    ), removed_links AS (
        DELETE FROM public.inventory_relationships r
        WHERE r.agent_id = NEW.agent_id AND r.tenant_id = NEW.tenant_id AND r.organization_id = NEW.organization_id
          AND r.kind = 'uses_docker_image'
          AND NOT EXISTS (SELECT 1 FROM links l
              WHERE l.kind = r.kind AND l.source_id = r.source_id AND l.target_id = r.target_id)
    )
    INSERT INTO public.inventory_relationships (agent_id, tenant_id, organization_id, source_id, target_id, kind)
    SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, source_id, target_id, kind
    FROM links
    ON CONFLICT DO NOTHING;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS reconcile_docker_asset_graph ON agent_inventory;
CREATE TRIGGER reconcile_docker_asset_graph
AFTER INSERT OR UPDATE OF tenant_id, organization_id, collected_at, report ON agent_inventory
FOR EACH ROW EXECUTE FUNCTION reconcile_docker_asset_graph();

-- Backfill any current Docker snapshots already held by the raw inventory API.
UPDATE agent_inventory i SET report = i.report
FROM agents a
WHERE a.id = i.agent_id AND a.tenant_id = i.tenant_id AND a.organization_id = i.organization_id
  AND jsonb_typeof(i.report -> 'docker_inventory') = 'object';

COMMIT;
