BEGIN;

ALTER TABLE inventory_assets DROP CONSTRAINT inventory_assets_kind_check;
ALTER TABLE inventory_assets ADD CONSTRAINT inventory_assets_kind_check
    CHECK (kind IN ('host', 'service', 'installed_package', 'docker_engine', 'docker_container',
                    'docker_image', 'network_interface', 'vmware_vcenter', 'vmware_host', 'vmware_vm'));

ALTER TABLE inventory_relationships DROP CONSTRAINT inventory_relationships_kind_check;
ALTER TABLE inventory_relationships ADD CONSTRAINT inventory_relationships_kind_check
    CHECK (kind IN ('hosts_service', 'has_installed_package', 'has_docker_engine', 'hosts_docker_container',
                    'has_docker_image', 'uses_docker_image', 'has_network_interface', 'observes_vcenter',
                    'manages_vmware_host', 'manages_vmware_vm', 'hosts_vmware_vm'));

CREATE OR REPLACE FUNCTION reconcile_vmware_asset_graph()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
DECLARE
    gateway_id UUID;
    vmware_inventory JSONB := NEW.report -> 'vmware_inventory';
    center_id TEXT := vmware_inventory ->> 'instance_id';
BEGIN
    UPDATE public.inventory_assets a SET retired_at = NEW.received_at
    WHERE a.agent_id = NEW.agent_id AND a.provider = 'vmware' AND a.retired_at IS NULL
      AND (a.tenant_id, a.organization_id) <> (NEW.tenant_id, NEW.organization_id);

    IF jsonb_typeof(vmware_inventory) IS DISTINCT FROM 'object' OR COALESCE(center_id, '') = '' THEN
        RETURN NEW;
    END IF;

    SELECT a.id INTO STRICT gateway_id FROM public.inventory_assets a
    WHERE a.agent_id = NEW.agent_id AND a.tenant_id = NEW.tenant_id AND a.organization_id = NEW.organization_id
      AND a.provider = 'agent' AND a.kind = 'host' AND a.retired_at IS NULL;

    WITH observations AS (
        SELECT 'vmware_vcenter' AS kind, jsonb_build_array(center_id) AS external_id,
            vmware_inventory ->> 'name' AS name, vmware_inventory - 'hosts' - 'virtual_machines' AS attributes
        UNION ALL
        SELECT 'vmware_host', jsonb_build_array(center_id, item ->> 'id'), item ->> 'name', item
        FROM jsonb_array_elements(CASE jsonb_typeof(vmware_inventory -> 'hosts')
            WHEN 'array' THEN vmware_inventory -> 'hosts' ELSE '[]' END) AS entries(item)
        WHERE COALESCE(item ->> 'id', '') <> '' AND COALESCE(item ->> 'name', '') <> ''
        UNION ALL
        SELECT 'vmware_vm', jsonb_build_array(center_id, item ->> 'id'), item ->> 'name', item
        FROM jsonb_array_elements(CASE jsonb_typeof(vmware_inventory -> 'virtual_machines')
            WHEN 'array' THEN vmware_inventory -> 'virtual_machines' ELSE '[]' END) AS entries(item)
        WHERE COALESCE(item ->> 'id', '') <> '' AND COALESCE(item ->> 'name', '') <> ''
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
        SELECT NEW.agent_id, NEW.tenant_id, NEW.organization_id, 'vmware', kind,
            identity_hash, external_id, name, attributes, NEW.collected_at, NEW.received_at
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
          AND a.organization_id = NEW.organization_id AND a.provider = 'vmware' AND a.retired_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM keyed k WHERE k.kind = a.kind AND k.identity_hash = a.identity_hash)
    ), links AS MATERIALIZED (
        SELECT gateway_id AS source_id, center.id AS target_id, 'observes_vcenter' AS kind
        FROM written center WHERE center.kind = 'vmware_vcenter'
        UNION ALL
        SELECT center.id, item.id,
            CASE item.kind WHEN 'vmware_host' THEN 'manages_vmware_host' ELSE 'manages_vmware_vm' END
        FROM written center CROSS JOIN written item
        WHERE center.kind = 'vmware_vcenter' AND item.kind IN ('vmware_host', 'vmware_vm')
        UNION ALL
        SELECT host.id, vm.id, 'hosts_vmware_vm'
        FROM written host JOIN written vm ON host.external_id = jsonb_build_array(center_id, vm.attributes ->> 'host_id')
        WHERE host.kind = 'vmware_host' AND vm.kind = 'vmware_vm'
    ), removed_placements AS (
        DELETE FROM public.inventory_relationships r
        WHERE r.agent_id = NEW.agent_id AND r.tenant_id = NEW.tenant_id AND r.organization_id = NEW.organization_id
          AND r.kind = 'hosts_vmware_vm'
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

DROP TRIGGER IF EXISTS reconcile_vmware_asset_graph ON agent_inventory;
CREATE TRIGGER reconcile_vmware_asset_graph
AFTER INSERT OR UPDATE OF tenant_id, organization_id, collected_at, report ON agent_inventory
FOR EACH ROW EXECUTE FUNCTION reconcile_vmware_asset_graph();

UPDATE agent_inventory i SET report = i.report
FROM agents a
WHERE a.id = i.agent_id AND a.tenant_id = i.tenant_id AND a.organization_id = i.organization_id
  AND jsonb_typeof(i.report -> 'vmware_inventory') = 'object';

COMMIT;
