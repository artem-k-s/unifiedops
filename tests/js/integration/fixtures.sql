\set ON_ERROR_STOP on
\getenv test_password UNIFIEDOPS_TEST_PASSWORD

BEGIN;

DO $$
BEGIN
    IF current_database() <> 'unifiedops_js' THEN
        RAISE EXCEPTION 'Fixtures require the disposable unifiedops_js database';
    END IF;
END $$;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

INSERT INTO tenants (id, name, slug) VALUES
    ('10000000-0000-4000-8000-000000000001', 'JS Test Tenant', 'js-test-tenant'),
    ('10000000-0000-4000-8000-000000000002', 'JS Other Tenant', 'js-other-tenant')
ON CONFLICT (id) DO NOTHING;

INSERT INTO organizations (id, tenant_id, name, slug) VALUES
    ('20000000-0000-4000-8000-000000000001', '10000000-0000-4000-8000-000000000001', 'JS East', 'js-east'),
    ('20000000-0000-4000-8000-000000000002', '10000000-0000-4000-8000-000000000001', 'JS West', 'js-west'),
    ('20000000-0000-4000-8000-000000000003', '10000000-0000-4000-8000-000000000002', 'JS Other', 'js-other')
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, tenant_id, username, email, password_hash, role)
SELECT id::uuid, tenant_id::uuid, username, username || '@example.test', crypt(:'test_password', gen_salt('bf', 10)), role
FROM (VALUES
    ('30000000-0000-4000-8000-000000000001', '10000000-0000-4000-8000-000000000001', 'js-test-admin', 'admin'),
    ('30000000-0000-4000-8000-000000000002', '10000000-0000-4000-8000-000000000001', 'js-test-operator', 'operator'),
    ('30000000-0000-4000-8000-000000000003', '10000000-0000-4000-8000-000000000001', 'js-test-viewer', 'viewer'),
    ('30000000-0000-4000-8000-000000000004', '10000000-0000-4000-8000-000000000002', 'js-test-other', 'viewer')
) AS fixture(id, tenant_id, username, role)
ON CONFLICT (id) DO UPDATE SET password_hash = EXCLUDED.password_hash;

INSERT INTO user_organizations (user_id, organization_id, role, status) VALUES
    ('30000000-0000-4000-8000-000000000002', '20000000-0000-4000-8000-000000000001', 'org_user', 'active'),
    ('30000000-0000-4000-8000-000000000003', '20000000-0000-4000-8000-000000000002', 'org_viewer', 'active'),
    ('30000000-0000-4000-8000-000000000004', '20000000-0000-4000-8000-000000000003', 'org_viewer', 'active')
ON CONFLICT (user_id, organization_id) DO NOTHING;

INSERT INTO agents (id, tenant_id, organization_id, hostname, platform) VALUES
    ('40000000-0000-4000-8000-000000000001', '10000000-0000-4000-8000-000000000001', '20000000-0000-4000-8000-000000000001', 'js-east-agent', 'windows'),
    ('40000000-0000-4000-8000-000000000002', '10000000-0000-4000-8000-000000000001', '20000000-0000-4000-8000-000000000002', 'js-west-agent', 'windows'),
    ('40000000-0000-4000-8000-000000000003', '10000000-0000-4000-8000-000000000002', '20000000-0000-4000-8000-000000000003', 'js-other-agent', 'windows'),
    ('40000000-0000-4000-8000-000000000004', '10000000-0000-4000-8000-000000000001', NULL, 'js-unassigned-agent', 'windows')
ON CONFLICT (id) DO NOTHING;

COMMIT;
