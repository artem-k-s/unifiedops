BEGIN;

ALTER TABLE inventory_assets DROP CONSTRAINT inventory_assets_kind_check;
ALTER TABLE inventory_assets ADD CONSTRAINT inventory_assets_kind_check
    CHECK (kind IN ('host', 'service', 'installed_package', 'docker_engine', 'docker_container',
                    'docker_image', 'network_interface', 'vmware_vcenter', 'vmware_host', 'vmware_vm',
                    'snmp_device', 'snmp_interface'));

ALTER TABLE inventory_relationships DROP CONSTRAINT inventory_relationships_kind_check;
ALTER TABLE inventory_relationships ADD CONSTRAINT inventory_relationships_kind_check
    CHECK (kind IN ('hosts_service', 'has_installed_package', 'has_docker_engine', 'hosts_docker_container',
                    'has_docker_image', 'uses_docker_image', 'has_network_interface', 'observes_vcenter',
                    'manages_vmware_host', 'manages_vmware_vm', 'hosts_vmware_vm',
                    'observes_snmp_device', 'has_snmp_interface'));

CREATE OR REPLACE FUNCTION reconcile_snmp_asset_graph()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
DECLARE
    gateway_id UUID;
    network_inventory JSONB := NEW.report -> 'snmp_inventory';
    engine_id TEXT := network_inventory ->> 'engine_id';
BEGIN
    UPDATE public.inventory_assets a SET retired_at = NEW.received_at
    WHERE a.agent_id = NEW.agent_id AND a.provider = 'snmp' AND a.retired_at IS NULL
      AND (a.tenant_id, a.organization_id) <> (NEW.tenant_id, NEW.organization_id);

    IF jsonb_typeof(network_inventory) IS DISTINCT FROM 'object' OR COALESCE(engine_id, '') = '' THEN
        RETURN NEW;
    END IF;

    SELECT a.id INTO STRICT gateway_id FROM public.inventory_assets a
    WHERE a.agent_id = NEW.agent_id AND a.tenant_id = NEW.tenant_id AND a.organization_id = NEW.organization_id
      AND a.provider = 'agent' AND a.kind = 'host' AND a.retired_at IS NULL;

    WITH observations AS (
        SELECT 'snmp_device' AS kind, jsonb_build_array(engine_id) AS external_id,
            network_inventory ->> 'name' AS name, network_inventory - 'interfaces' AS attributes
        UNION ALL
        SELECT 'snmp_interface', jsonb_build_array(engine_id, item ->> 'index'), item ->> 'name', item
        FROM jsonb_array_elements(CASE jsonb_typeof(network_inventory -> 'interfaces')
            WHEN 'array' THEN network_inventory -> 'interfaces' ELSE '[]' END) AS entries(item)
        WHERE jsonb_typeof(item -> 'index') = 'number' AND COALESCE(item ->> 'name', '') <> ''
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
        SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, 'snmp', kind,
            identity_hash, external_id, name, attributes, NEW.collected_at, NEW.received_at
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
          AND a.organization_id = NEW.organization_id AND a.provider = 'snmp' AND a.retired_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM keyed k WHERE k.kind = a.kind AND k.identity_hash = a.identity_hash)
    ), links AS (
        SELECT gateway_id AS source_id, device.id AS target_id, 'observes_snmp_device' AS kind
        FROM written device WHERE device.kind = 'snmp_device'
        UNION ALL
        SELECT device.id, adapter.id, 'has_snmp_interface'
        FROM written device CROSS JOIN written adapter
        WHERE device.kind = 'snmp_device' AND adapter.kind = 'snmp_interface'
    )
    INSERT INTO public.inventory_relationships (agent_id, tenant_id, organization_id, source_id, target_id, kind)
    SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, source_id, target_id, kind
    FROM links
    ON CONFLICT DO NOTHING;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS reconcile_snmp_asset_graph ON agent_inventory;
CREATE TRIGGER reconcile_snmp_asset_graph
AFTER INSERT OR UPDATE OF tenant_id, organization_id, collected_at, report ON agent_inventory
FOR EACH ROW EXECUTE FUNCTION reconcile_snmp_asset_graph();

UPDATE agent_inventory i SET report = i.report
FROM agents a
WHERE a.id = i.agent_id AND a.tenant_id = i.tenant_id AND a.organization_id = i.organization_id
  AND jsonb_typeof(i.report -> 'snmp_inventory') = 'object';

COMMIT;
