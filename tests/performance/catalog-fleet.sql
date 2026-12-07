\set ON_ERROR_STOP on
DO $$
BEGIN
    IF current_database() <> 'unifiedops_js' THEN
        RAISE EXCEPTION 'This fixture requires the disposable unifiedops_js database';
    END IF;
END $$;

\timing on
INSERT INTO agents (id, tenant_id, organization_id, hostname, platform)
SELECT md5('fleet-agent-' || n)::uuid, '10000000-0000-4000-8000-000000000001',
       CASE WHEN n % 2 = 0 THEN '20000000-0000-4000-8000-000000000002'::uuid
            ELSE '20000000-0000-4000-8000-000000000001'::uuid END,
       'fleet-node-' || lpad(n::text, 4, '0'), 'linux'
FROM generate_series(1, 1000) n;

WITH packages AS (
    SELECT jsonb_agg(jsonb_build_object(
        'name', 'fleet-package-' || lpad(n::text, 3, '0'), 'version', '2.4-1',
        'architecture', 'amd64', 'source', 'dpkg'
    ) ORDER BY n) AS items
    FROM generate_series(1, 100) n
), agent_reports AS (
    SELECT a.*, substring(hostname FROM 12)::integer AS ordinal
    FROM agents a
    WHERE a.tenant_id = '10000000-0000-4000-8000-000000000001' AND a.hostname LIKE 'fleet-node-%'
)
INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, received_at, report)
SELECT a.id, a.tenant_id, a.organization_id, NOW() - a.ordinal * INTERVAL '1 millisecond', NOW(),
       jsonb_build_object(
           'hardware', jsonb_build_object('cpu_count', 4),
           'operating_system', jsonb_build_object('name', 'linux'),
           'network_inventory', '{"interfaces":[{"name":"eth0","mtu":1500},{"name":"eth1","mtu":9000}]}'::jsonb,
           'service_inventory', '{"services":[{"name":"cron","type":"systemd"},{"name":"database","type":"systemd"},{"name":"collector","type":"systemd"}]}'::jsonb,
           'package_inventory', jsonb_build_object('packages',
               packages.items || CASE WHEN a.ordinal = 1 THEN
                   '[{"name":"fleet-unique-marker","version":"1","architecture":"amd64","source":"dpkg"}]'::jsonb
               ELSE '[]'::jsonb END)
       ) || CASE WHEN a.ordinal <= 100 THEN jsonb_build_object('docker_inventory', jsonb_build_object(
           'engine', '{"version":"29.1"}'::jsonb,
           'images', (SELECT jsonb_agg(jsonb_build_object(
               'id', 'sha256:' || encode(sha256(convert_to(a.id::text || ':image:' || n, 'UTF8')), 'hex'),
               'repo_tags', jsonb_build_array('fleet-image:' || n)
           )) FROM generate_series(1, 3) n),
           'containers', (SELECT jsonb_agg(jsonb_build_object(
               'id', a.id::text || ':' || n,
               'image_id', 'sha256:' || encode(sha256(convert_to(a.id::text || ':image:' || n, 'UTF8')), 'hex'),
               'names', jsonb_build_array('fleet-container-' || n)
           )) FROM generate_series(1, 2) n)
       )) ELSE '{}'::jsonb END
FROM agent_reports a CROSS JOIN packages;

WITH sample_findings AS (
    SELECT jsonb_agg(jsonb_build_object(
        'vulnerability_id', 'FIXTURE-' || n, 'package', 'fleet-package-001', 'installed_version', '2.4-1',
        'fixed_version', '2.4-2', 'class', 'os-pkgs', 'ecosystem', 'debian',
        'severity', CASE n % 5 WHEN 0 THEN 'CRITICAL' WHEN 1 THEN 'HIGH'
                    WHEN 2 THEN 'MEDIUM' WHEN 3 THEN 'LOW' ELSE 'UNKNOWN' END
    )) AS findings FROM generate_series(1, 40) n
)
INSERT INTO trivy_image_scans (asset_id, image_digest, findings)
SELECT a.id, a.external_id ->> 0, f.findings
FROM inventory_assets a CROSS JOIN sample_findings f
WHERE a.kind = 'docker_image';

INSERT INTO trivy_image_exceptions
    (asset_id, finding_key, vulnerability_id, package, installed_version, class, ecosystem, reason, expires_at)
SELECT asset_id, sha256(convert_to('["FIXTURE-1", "fleet-package-001", "2.4-1", "os-pkgs", "debian"]', 'UTF8')),
       'FIXTURE-1', 'fleet-package-001', '2.4-1', 'os-pkgs', 'debian', 'Synthetic exception', NOW() + INTERVAL '1 day'
FROM trivy_image_scans ORDER BY asset_id LIMIT 30;

ANALYZE agents;
ANALYZE agent_inventory;
ANALYZE inventory_assets;
ANALYZE inventory_relationships;
ANALYZE trivy_image_scans;
ANALYZE trivy_image_exceptions;
SELECT count(*) AS active_assets FROM inventory_assets WHERE retired_at IS NULL;
