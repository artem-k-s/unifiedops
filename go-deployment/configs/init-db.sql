-- UnifiedOps Database Initialization

-- Create tenants table
CREATE TABLE IF NOT EXISTS tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) UNIQUE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Create users table
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    username VARCHAR(255) NOT NULL,
    email VARCHAR(255) NOT NULL,
    first_name VARCHAR(255),
    last_name VARCHAR(255),
    organization VARCHAR(255), -- Deprecated: kept for backward compatibility
    organization_id UUID, -- NEW: references organizations table
    password_hash VARCHAR(255) NOT NULL,
    role VARCHAR(50) NOT NULL DEFAULT 'viewer',
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    last_login TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, username)
);

-- Create organizations table
CREATE TABLE IF NOT EXISTS organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL,
    description TEXT,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, slug)
);

CREATE INDEX IF NOT EXISTS idx_organizations_tenant_id ON organizations(tenant_id);
CREATE INDEX IF NOT EXISTS idx_organizations_status ON organizations(status);

-- Add foreign key to users after organizations table is created
ALTER TABLE users ADD CONSTRAINT fk_users_organization 
    FOREIGN KEY (organization_id) REFERENCES organizations(id);
    
CREATE INDEX IF NOT EXISTS idx_users_organization_id ON users(organization_id);

-- Create sessions table for web authentication
CREATE TABLE IF NOT EXISTS sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_token VARCHAR(255) UNIQUE NOT NULL,
    ip_address INET,
    user_agent TEXT,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    last_activity TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sessions_token ON sessions(session_token);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

-- Create agents table
CREATE TABLE IF NOT EXISTS agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    organization_id UUID REFERENCES organizations(id),
    hostname VARCHAR(255) NOT NULL,
    ip_address INET,
    platform VARCHAR(50) NOT NULL,
    architecture VARCHAR(50),
    os_name VARCHAR(255),
    os_version VARCHAR(255),
    agent_version VARCHAR(50),
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    last_heartbeat TIMESTAMP,
    csr TEXT,
    certificate TEXT,
    certificate_expires_at TIMESTAMP,
    enrollment_public_key_sha256 TEXT,
    registered_at TIMESTAMP NOT NULL DEFAULT NOW(),
    approved_at TIMESTAMP,
    approved_by UUID REFERENCES users(id),
    cpu_count INTEGER,
    memory_total BIGINT,
    tags TEXT[],
    metadata JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_agents_enrollment_public_key_sha256 ON agents(enrollment_public_key_sha256);
CREATE INDEX IF NOT EXISTS idx_agents_status ON agents(status);
CREATE INDEX IF NOT EXISTS idx_agents_tenant_id ON agents(tenant_id);
CREATE INDEX IF NOT EXISTS idx_agents_organization_id ON agents(organization_id);

CREATE TABLE IF NOT EXISTS agent_inventory (
    agent_id UUID PRIMARY KEY REFERENCES agents(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    collected_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    report JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS inventory_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('host', 'service', 'installed_package', 'docker_engine', 'docker_container',
                                'docker_image', 'network_interface', 'vmware_vcenter', 'vmware_host', 'vmware_vm',
                                'snmp_device', 'snmp_interface')),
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
    kind TEXT NOT NULL CHECK (kind IN ('hosts_service', 'has_installed_package', 'has_docker_engine',
                                'hosts_docker_container', 'has_docker_image', 'uses_docker_image',
                                'has_network_interface', 'observes_vcenter', 'manages_vmware_host',
                                'manages_vmware_vm', 'hosts_vmware_vm',
                                'observes_snmp_device', 'has_snmp_interface')),
    PRIMARY KEY (source_id, target_id, kind),
    CHECK (source_id <> target_id),
    FOREIGN KEY (source_id, agent_id, tenant_id, organization_id)
        REFERENCES inventory_assets(id, agent_id, tenant_id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (target_id, agent_id, tenant_id, organization_id)
        REFERENCES inventory_assets(id, agent_id, tenant_id, organization_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_inventory_assets_active_catalog
    ON inventory_assets(tenant_id, observed_at DESC, id DESC) WHERE retired_at IS NULL;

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

CREATE TABLE IF NOT EXISTS trivy_image_scans (
    asset_id UUID PRIMARY KEY REFERENCES inventory_assets(id) ON DELETE CASCADE,
    image_digest TEXT NOT NULL,
    scanned_at TIMESTAMPTZ,
    imported_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    imported_by UUID REFERENCES users(id) ON DELETE SET NULL,
    findings JSONB NOT NULL CHECK (jsonb_typeof(findings) = 'array')
);

CREATE TABLE IF NOT EXISTS trivy_image_sboms (
    asset_id UUID PRIMARY KEY REFERENCES inventory_assets(id) ON DELETE CASCADE,
    image_digest TEXT NOT NULL,
    spec_version TEXT NOT NULL,
    generated_at TIMESTAMPTZ,
    imported_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    imported_by UUID REFERENCES users(id) ON DELETE SET NULL,
    components JSONB NOT NULL CHECK (jsonb_typeof(components) = 'array')
);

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

-- Create jobs table
CREATE TABLE IF NOT EXISTS jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    job_type VARCHAR(100) NOT NULL,
    target_type VARCHAR(50) NOT NULL,
    target_ids UUID[],
    payload JSONB NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status);

-- Create job_executions table
CREATE TABLE IF NOT EXISTS job_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL REFERENCES jobs(id),
    agent_id UUID NOT NULL REFERENCES agents(id),
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    stdout TEXT,
    stderr TEXT,
    exit_code INTEGER,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Create audit_log table
CREATE TABLE IF NOT EXISTS audit_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type VARCHAR(50) NOT NULL,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actor VARCHAR(255) NOT NULL,
    ip_address INET,
    user_agent TEXT,
    resource_type VARCHAR(50),
    resource_id VARCHAR(255),
    resource_name VARCHAR(255),
    action VARCHAR(100),
    status VARCHAR(50),
    message TEXT,
    error_details TEXT,
    agent_id UUID,
    tenant_id UUID,
    user_id UUID,
    request_id VARCHAR(100),
    duration_ms INTEGER,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT check_event_type CHECK (event_type IN (
        'auth_login', 'auth_logout', 'auth_failed', 'view_page', 'view_data',
        'command_execute', 'service_control', 'config_change',
        'agent_approve', 'agent_reject', 'agent_delete', 'system_event'
    ))
);

CREATE INDEX IF NOT EXISTS idx_audit_timestamp ON audit_log(timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_event_type_time ON audit_log(event_type, timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_actor ON audit_log(actor, timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_agent ON audit_log(agent_id, timestamp DESC) WHERE agent_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_audit_resource ON audit_log(resource_type, resource_id, timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_status ON audit_log(status, timestamp DESC);

BEGIN;
-- Audit v1. Keep this block identical in init-db.sql and migration 027.
-- Identity is a historical snapshot. No live tenant/user/agent dependencies.
CREATE TABLE public.audit_events (
    schema_version smallint NOT NULL CHECK (schema_version = 1),
    event_id uuid PRIMARY KEY,
    occurred_at timestamptz NOT NULL CHECK (isfinite(occurred_at) AND occurred_at > '0001-01-01 00:00:00+00'),
    correlation_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    actor_type varchar(32) NOT NULL,
    actor_id uuid,
    tenant_id uuid,
    organization_id uuid,
    target_type varchar(50) NOT NULL,
    target_id uuid,
    action varchar(100) NOT NULL,
    result varchar(16) NOT NULL,
    reason_code varchar(64),
    source varchar(32) NOT NULL CHECK (source IN ('web','rest')),
    metadata jsonb NOT NULL CHECK (jsonb_typeof(metadata)='object' AND octet_length(metadata::text)<=256),
    request_id varchar(100),
    persisted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT audit_v4_ids CHECK (
        event_id::text ~ '^.{14}4...-[89ab]' AND correlation_id::text ~ '^.{14}4...-[89ab]'
        AND operation_id::text ~ '^.{14}4...-[89ab]' AND event_id <> correlation_id
        AND event_id <> operation_id AND correlation_id <> operation_id),
    CONSTRAINT audit_identity CHECK (
        NOT (ARRAY[actor_id,tenant_id,organization_id,target_id] @> ARRAY['00000000-0000-0000-0000-000000000000'::uuid])
        AND ((actor_type='user' AND actor_id IS NOT NULL AND tenant_id IS NOT NULL AND target_id IS NOT NULL)
          OR (actor_type='unknown' AND action='auth.login' AND result<>'success'
              AND actor_id IS NULL AND tenant_id IS NULL AND organization_id IS NULL AND target_id IS NULL))),
    CONSTRAINT audit_outcome CHECK (
        (result IN ('attempt','success') AND reason_code IS NULL)
        OR (reason_code IS NOT NULL AND (
            (result='denied' AND (reason_code='forbidden' OR (action='auth.login' AND reason_code='invalid_credentials')))
            OR (result IN ('failed','unknown') AND reason_code='internal_error')))),
    CONSTRAINT audit_action CHECK (
        (action='auth.login' AND target_type='session' AND metadata='{"method":"password"}')
        OR (action='user.role_change' AND target_type='user'
            AND metadata IN ('{"role":"admin"}','{"role":"operator"}','{"role":"viewer"}'))
        OR (action='agent.approve' AND target_type='agent' AND metadata='{}'))
);
CREATE INDEX audit_events_tenant_time ON public.audit_events (tenant_id, occurred_at DESC, event_id);

-- No delivered state or ACK until independent delivery verification exists.
CREATE TABLE public.audit_outbox (
    event_id uuid PRIMARY KEY REFERENCES public.audit_events(event_id) ON DELETE RESTRICT,
    state varchar(16) NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','leased','retry')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT clock_timestamp() CHECK (isfinite(next_attempt_at)),
    lease_id uuid,
    lease_until timestamptz,
    CHECK ((state='leased' AND lease_id IS NOT NULL AND lease_until IS NOT NULL AND isfinite(lease_until))
        OR (state<>'leased' AND lease_id IS NULL AND lease_until IS NULL))
);
CREATE INDEX audit_outbox_schedule ON public.audit_outbox (state, next_attempt_at);

-- Column grants suffice. The invoker can supply only event_id to the queue.
-- A duplicate event fails with 23505; never turn a conflicting retry into success.
CREATE FUNCTION public.enqueue_audit_event() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    INSERT INTO public.audit_outbox(event_id) VALUES (NEW.event_id);
    IF NOT FOUND THEN
        RAISE EXCEPTION 'Missing mandatory audit outbox row';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER enqueue_audit_event AFTER INSERT ON public.audit_events
    FOR EACH ROW EXECUTE FUNCTION public.enqueue_audit_event();
REVOKE ALL ON public.audit_events, public.audit_outbox FROM PUBLIC;
REVOKE ALL ON FUNCTION public.enqueue_audit_event() FROM PUBLIC;
-- End audit v1.
COMMIT;

-- Insert default tenant
INSERT INTO tenants (id, name, slug, status)
VALUES ('00000000-0000-0000-0000-000000000001', 'Default', 'default', 'active')
ON CONFLICT (id) DO NOTHING;

-- Insert the organization required for initial setup
INSERT INTO organizations (id, tenant_id, name, slug, description, status)
VALUES ('00000000-0000-0000-0000-000000000011', '00000000-0000-0000-0000-000000000001', 'Default Organization', 'default-organization', 'Default organization for initial setup', 'active')
ON CONFLICT (tenant_id, slug) DO NOTHING;

-- Grant permissions
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO aidevops;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO aidevops;

-- Create API keys table for agent authentication
CREATE TABLE IF NOT EXISTS api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    organization_id UUID REFERENCES organizations(id),
    key_hash BYTEA NOT NULL CHECK (octet_length(key_hash) = 32),
    name VARCHAR(255) NOT NULL,
    description TEXT,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    expires_at TIMESTAMPTZ,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_api_keys_key_hash ON api_keys(key_hash);
CREATE INDEX IF NOT EXISTS idx_api_keys_status ON api_keys(status);
CREATE INDEX IF NOT EXISTS idx_api_keys_organization_id ON api_keys(organization_id);

-- Create user_organizations table (many-to-many relationship)
CREATE TABLE IF NOT EXISTS user_organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    role VARCHAR(50) NOT NULL DEFAULT 'org_user',
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    is_primary BOOLEAN DEFAULT false,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(user_id, organization_id)
);

CREATE INDEX IF NOT EXISTS idx_user_organizations_primary ON user_organizations(user_id, is_primary) WHERE is_primary = true;

-- Create agent_commands table
CREATE TABLE IF NOT EXISTS agent_commands (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    command TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    exit_code INTEGER,
    stdout TEXT,
    stderr TEXT,
    error TEXT,
    timeout_seconds INTEGER NOT NULL DEFAULT 30,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    created_by VARCHAR(255) DEFAULT 'system'
);

COMMENT ON TABLE agent_commands IS 'Queue of commands to execute on agents';
COMMENT ON COLUMN agent_commands.status IS 'pending, running, completed, failed, timeout';
COMMENT ON COLUMN agent_commands.timeout_seconds IS 'Command timeout in seconds (max 300)';

CREATE INDEX IF NOT EXISTS idx_agent_commands_agent_id ON agent_commands(agent_id);
CREATE INDEX IF NOT EXISTS idx_agent_commands_status ON agent_commands(status);
CREATE INDEX IF NOT EXISTS idx_agent_commands_created_at ON agent_commands(created_at DESC);

-- Create services table
CREATE TABLE IF NOT EXISTS services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    display_name VARCHAR(255),
    status VARCHAR(50) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT false,
    description TEXT,
    service_type VARCHAR(50),
    discovered_at TIMESTAMP NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(agent_id, name)
);

COMMENT ON TABLE services IS 'Discovered services on agents (systemd, Windows Services, etc)';
COMMENT ON COLUMN services.status IS 'running, stopped, failed, unknown';
COMMENT ON COLUMN services.service_type IS 'systemd, windows-service, docker, etc';
COMMENT ON COLUMN services.last_seen_at IS 'Last time service was seen during discovery scan';

CREATE INDEX IF NOT EXISTS idx_services_agent_id ON services(agent_id);
CREATE INDEX IF NOT EXISTS idx_services_status ON services(status);
CREATE INDEX IF NOT EXISTS idx_services_name ON services(name);
CREATE INDEX IF NOT EXISTS idx_services_agent_status ON services(agent_id, status);
CREATE INDEX IF NOT EXISTS idx_services_last_seen ON services(last_seen_at DESC);

-- Service restart approval requests
CREATE TABLE IF NOT EXISTS service_restart_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    agent_key_sha256 TEXT NOT NULL CHECK (agent_key_sha256 ~ '^[0-9a-f]{64}$'),
    unit TEXT NOT NULL CHECK (unit ~ '^[A-Za-z0-9][A-Za-z0-9_.:@-]{0,246}\.service$' AND position('@.' in unit) = 0),
    requested_by UUID NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL,
    request_expires_at TIMESTAMPTZ NOT NULL CHECK (request_expires_at > requested_at),
    approved_by UUID,
    approved_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    CHECK (
        (approved_by IS NULL AND approved_at IS NULL AND expires_at IS NULL)
        OR (approved_by IS NOT NULL AND approved_at IS NOT NULL AND expires_at IS NOT NULL
            AND approved_by <> requested_by AND approved_at >= requested_at
            AND approved_at < request_expires_at AND expires_at > approved_at)
    )
);

CREATE INDEX IF NOT EXISTS idx_service_restart_requests_agent
    ON service_restart_requests (tenant_id, agent_id, requested_at DESC);

BEGIN;

ALTER TABLE api_keys ALTER COLUMN expires_at SET DEFAULT (now() + interval '90 days');

-- No cascading references: deleting an agent or tenant must not undo revocation.
CREATE TABLE IF NOT EXISTS revoked_agent_keys (
    spki_sha256 text PRIMARY KEY CHECK (spki_sha256 ~ '^[0-9a-f]{64}$'),
    agent_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    revoked_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    revoked_by text NOT NULL
);

CREATE OR REPLACE FUNCTION guard_agent_spki() RETURNS trigger
LANGUAGE plpgsql VOLATILE SET search_path = pg_catalog, public AS $$
BEGIN
    IF NEW.enrollment_public_key_sha256 IS NULL THEN
        RETURN NEW;
    END IF;
    -- Serialize with retirement even when the previous agent row has disappeared.
    PERFORM pg_advisory_xact_lock(hashtextextended(NEW.enrollment_public_key_sha256, 257));
    IF EXISTS (SELECT FROM public.revoked_agent_keys WHERE spki_sha256 = NEW.enrollment_public_key_sha256) THEN
        IF TG_OP = 'INSERT' THEN
            RETURN NULL; -- Register maps an empty RETURNING result to PermissionDenied.
        END IF;
        RAISE EXCEPTION 'retired agent key' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS guard_agent_spki ON agents;
CREATE TRIGGER guard_agent_spki BEFORE INSERT OR UPDATE OF enrollment_public_key_sha256
    ON agents FOR EACH ROW EXECUTE FUNCTION guard_agent_spki();

-- NULL replacement explicitly revokes without binding another certificate.
CREATE OR REPLACE FUNCTION retire_agent_key(
    p_tenant uuid, p_org uuid, p_agent uuid, p_expected text, p_replacement text
) RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, public AS $$
DECLARE
    lock_id bigint;
    operation text := CASE WHEN p_replacement IS NULL THEN 'agent_key_revoke' ELSE 'agent_key_rotate' END;
BEGIN
    IF p_expected IS NULL OR p_expected !~ '^[0-9a-f]{64}$'
        OR p_replacement = p_expected OR p_replacement !~ '^[0-9a-f]{64}$' THEN
        RAISE EXCEPTION 'invalid agent key transition' USING ERRCODE = '22023';
    END IF;
    -- Always take locks in the same order, before locking the agent row.
    FOR lock_id IN SELECT hashtextextended(k, 257) FROM unnest(ARRAY[p_expected,p_replacement]) k
                   WHERE k IS NOT NULL ORDER BY 1 LOOP
        PERFORM pg_advisory_xact_lock(lock_id);
    END LOOP;
    UPDATE public.agents SET enrollment_public_key_sha256 = p_replacement, updated_at = clock_timestamp()
    WHERE id = p_agent AND tenant_id = p_tenant AND organization_id = p_org
        AND enrollment_public_key_sha256 = p_expected;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'agent binding does not match' USING ERRCODE = 'P0002';
    END IF;
    INSERT INTO public.revoked_agent_keys(spki_sha256, agent_id, tenant_id, organization_id, revoked_by)
        VALUES (p_expected, p_agent, p_tenant, p_org, session_user);
    INSERT INTO public.audit_log(event_type, actor, resource_type, resource_id, action, status, agent_id, tenant_id, metadata)
        VALUES ('config_change', session_user, 'agent', p_agent::text, operation, 'success', p_agent, p_tenant,
            jsonb_build_object('organization_id', p_org, 'previous_spki', p_expected, 'replacement_spki', p_replacement));
END;
$$;
REVOKE ALL ON FUNCTION retire_agent_key(uuid, uuid, uuid, text, text) FROM PUBLIC;

COMMIT;

-- Migration 029: Service restart delivery state.
ALTER TABLE service_restart_requests
    ADD COLUMN IF NOT EXISTS delivered_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS completed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS outcome TEXT CHECK (outcome IN ('succeeded', 'failed', 'unknown'));

CREATE INDEX IF NOT EXISTS idx_service_restart_delivery
    ON service_restart_requests (tenant_id, organization_id, agent_id, approved_at)
    WHERE approved_at IS NOT NULL AND delivered_at IS NULL;
