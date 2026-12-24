-- Fleet report load check for 1000 agents.
--
-- Run against a disposable database only. The script creates a synthetic tenant,
-- organization, agents, inventory rows, host assets and Trivy scans, then runs the
-- three statements the manager report executes per request with EXPLAIN ANALYZE.
--
--   createdb unifiedops_fleet_check
--   psql -v ON_ERROR_STOP=1 -d unifiedops_fleet_check -f tests/performance/fleet-report-1000.sql
--
-- It is not part of CI: hosted CI proves correctness, this proves the plan and the
-- cost on a realistic fleet. Record the reported times in the PR review.
--
-- Acceptance budget on a 2 vCPU / 4 GiB PostgreSQL 15 instance:
--   devices statement   < 150 ms
--   vulnerability query < 400 ms
--   trend query         < 100 ms
-- More than that means the indexes are not being used and must be investigated.

\set ON_ERROR_STOP on
\timing on

BEGIN;

-- Clean slate for the synthetic scope only.
DO $$
DECLARE
    v_tenant uuid;
    v_org uuid;
    v_agent uuid;
BEGIN
    INSERT INTO tenants (name, slug) VALUES ('Fleet Load', 'fleet-load') RETURNING id INTO v_tenant;
    INSERT INTO organizations (tenant_id, name, slug) VALUES (v_tenant, 'Fleet Load Org', 'fleet-load-org')
        RETURNING id INTO v_org;

    FOR i IN 1..1000 LOOP
        INSERT INTO agents (tenant_id, organization_id, hostname, platform, os_name, status,
                            last_heartbeat, enrollment_public_key_sha256)
        VALUES (v_tenant, v_org, 'load-' || i,
                CASE WHEN i % 3 = 0 THEN 'windows' ELSE 'linux' END,
                CASE WHEN i % 3 = 0 THEN 'Windows 11 Pro' ELSE 'Ubuntu 24.04 LTS' END,
                'active',
                statement_timestamp() - (i % 10) * interval '1 minute',
                lpad(to_hex(i), 64, '0'))
        RETURNING id INTO v_agent;

        INSERT INTO agent_inventory (agent_id, tenant_id, organization_id, collected_at, received_at, report)
        VALUES (v_agent, v_tenant, v_org, statement_timestamp() - (i % 8) * interval '1 hour',
                statement_timestamp() - (i % 8) * interval '1 hour',
                jsonb_build_object('operating_system', jsonb_build_object('name', 'Ubuntu 24.04.1 LTS')));
    END LOOP;
END $$;

-- Host assets for a tenth of the fleet plus one Trivy host scan each, so the
-- vulnerability statement has real work without dominating the run.
\set org_id '(SELECT id FROM organizations WHERE slug = ''fleet-load-org'')'
\set tenant_id '(SELECT tenant_id FROM organizations WHERE slug = ''fleet-load-org'')'

INSERT INTO inventory_assets (agent_id, tenant_id, organization_id, provider, kind, identity_hash,
                              external_id, name, attributes, observed_at, received_at)
SELECT a.id, a.tenant_id, a.organization_id, 'agent', 'host',
       sha256(convert_to(a.hostname, 'UTF8')),
       jsonb_build_object('hostname', a.hostname), a.hostname, '{}',
       statement_timestamp(), statement_timestamp()
FROM agents a
JOIN organizations o ON o.id = a.organization_id AND o.slug = 'fleet-load-org'
WHERE a.hostname NOT LIKE '%0'
LIMIT 100;

INSERT INTO trivy_host_scans (asset_id, os_family, os_version, package_source, package_count,
                             package_fingerprint, inventory_observed_at, scanned_at, imported_at, findings)
SELECT v.id, 'ubuntu', '24.04', 'dpkg', 1, sha256(convert_to(v.name, 'UTF8')),
       statement_timestamp(), statement_timestamp(), statement_timestamp() - (row_number() OVER ()) * interval '1 hour',
       jsonb_build_array(
           jsonb_build_object('vulnerability_id', 'CVE-2026-0001', 'package', 'openssl',
                              'installed_version', '1.0', 'fixed_version', '1.1', 'severity', 'HIGH'),
           jsonb_build_object('vulnerability_id', 'CVE-2026-0002', 'package', 'curl',
                              'installed_version', '1.0', 'fixed_version', '1.1', 'severity', 'CRITICAL'))
FROM inventory_assets v
JOIN organizations o ON o.id = v.organization_id AND o.slug = 'fleet-load-org'
WHERE v.kind = 'host';

COMMIT;

ANALYZE agents;
ANALYZE agent_inventory;
ANALYZE inventory_assets;
ANALYZE trivy_host_scans;

\echo '=== devices (fleet_device_query) ==='
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF)
WITH scoped AS (
    SELECT a.id, a.status, a.last_heartbeat,
           coalesce(nullif(a.os_name, ''), i.report #>> '{operating_system,name}') AS os_name,
           coalesce(nullif(a.platform, ''), '') AS platform,
           i.collected_at
    FROM agents a
    LEFT JOIN agent_inventory i
      ON i.agent_id = a.id AND i.tenant_id = a.tenant_id AND i.organization_id = a.organization_id
    WHERE (NULL::uuid IS NULL OR a.organization_id = NULL::uuid)
      AND a.tenant_id = (SELECT tenant_id FROM organizations WHERE slug = 'fleet-load-org')
      AND (NULL::uuid IS NULL OR EXISTS (
          SELECT 1 FROM user_organizations uo
          JOIN organizations o ON o.id = uo.organization_id AND o.tenant_id = a.tenant_id
          WHERE uo.organization_id = a.organization_id AND uo.user_id = NULL::uuid AND uo.status = 'active'))
)
SELECT
    count(*),
    count(*) FILTER (WHERE status = 'active' AND last_heartbeat >= statement_timestamp() - interval '2 minutes'),
    count(*) FILTER (WHERE status = 'active' AND (last_heartbeat IS NULL OR last_heartbeat < statement_timestamp() - interval '2 minutes')),
    count(*) FILTER (WHERE status = 'pending'),
    count(*) FILTER (WHERE status NOT IN ('active', 'pending')),
    count(*) FILTER (WHERE lower(coalesce(os_name, '')) LIKE '%server%' OR lower(coalesce(platform, '')) = 'linux'),
    count(*) FILTER (WHERE lower(coalesce(platform, '')) = 'windows' AND lower(coalesce(os_name, '')) NOT LIKE '%server%'),
    count(*) FILTER (WHERE collected_at IS NOT NULL AND collected_at >= statement_timestamp() - interval '24 hours'),
    count(*) FILTER (WHERE collected_at IS NOT NULL AND collected_at < statement_timestamp() - interval '24 hours'),
    count(*) FILTER (WHERE collected_at IS NULL),
    max(collected_at)
FROM scoped;

\echo '=== vulnerabilities (fleet_vulnerability_query) ==='
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF)
WITH scoped_agents AS (
    SELECT a.id FROM agents a
    WHERE a.tenant_id = (SELECT tenant_id FROM organizations WHERE slug = 'fleet-load-org')
), hosts AS (
    SELECT v.id FROM inventory_assets v
    JOIN scoped_agents sa ON sa.id = v.agent_id
    WHERE v.kind = 'host' AND v.retired_at IS NULL
), host_scans AS (
    SELECT s.asset_id, s.findings FROM trivy_host_scans s JOIN hosts h ON h.id = s.asset_id
), findings AS (
    SELECT f.severity, false AS excepted
    FROM host_scans s CROSS JOIN LATERAL jsonb_to_recordset(s.findings) AS f(severity text)
)
SELECT
    (SELECT count(*) FROM host_scans),
    0,
    (SELECT count(*) FROM hosts),
    (SELECT count(*) FROM hosts h WHERE NOT EXISTS (SELECT 1 FROM trivy_host_scans s WHERE s.asset_id = h.id)),
    (SELECT count(*) FROM findings WHERE NOT excepted AND severity = 'CRITICAL'),
    (SELECT count(*) FROM findings WHERE NOT excepted AND severity = 'HIGH'),
    (SELECT count(*) FROM findings WHERE NOT excepted AND severity = 'MEDIUM'),
    (SELECT count(*) FROM findings WHERE NOT excepted AND severity = 'LOW'),
    (SELECT count(*) FROM findings WHERE NOT excepted AND severity NOT IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    (SELECT count(*) FROM findings WHERE excepted);

\echo '=== trend (fleet_trend_query) ==='
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF)
WITH scoped_agents AS (
    SELECT a.id, a.registered_at FROM agents a
    WHERE a.tenant_id = (SELECT tenant_id FROM organizations WHERE slug = 'fleet-load-org')
), days AS (
    SELECT generate_series(
        date_trunc('day', statement_timestamp()) - interval '6 days',
        date_trunc('day', statement_timestamp()), interval '1 day')::date AS day
), enrolled AS (
    SELECT registered_at::date AS day, count(*) AS total FROM scoped_agents GROUP BY 1
), scanned AS (
    SELECT day, sum(total) AS total FROM (
        SELECT s.imported_at::date AS day, count(*) AS total
        FROM trivy_host_scans s
        JOIN inventory_assets v ON v.id = s.asset_id
        JOIN scoped_agents sa ON sa.id = v.agent_id
        GROUP BY 1
        UNION ALL
        SELECT s.imported_at::date AS day, count(*) AS total
        FROM trivy_image_scans s
        JOIN inventory_assets v ON v.id = s.asset_id
        JOIN scoped_agents sa ON sa.id = v.agent_id
        GROUP BY 1
    ) unions GROUP BY day
)
SELECT to_char(d.day, 'YYYY-MM-DD'), coalesce(e.total, 0), coalesce(s.total, 0)
FROM days d
LEFT JOIN enrolled e ON e.day = d.day
LEFT JOIN scanned s ON s.day = d.day
ORDER BY d.day;

\echo 'Cleanup: drop the disposable database instead of deleting these rows.'
