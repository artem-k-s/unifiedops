-- Run as the owner in aidevops, after 026. Never reuse an unrelated cluster role.
BEGIN;
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='unifiedops_app') THEN
        CREATE ROLE unifiedops_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;
    ELSIF EXISTS (SELECT FROM pg_roles WHERE rolname='unifiedops_app'
        AND (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR NOT rolcanlogin))
        OR EXISTS (SELECT FROM pg_auth_members WHERE member='unifiedops_app'::regrole) THEN
        RAISE EXCEPTION 'unexpected application privileges';
    END IF;
END $$;
GRANT USAGE ON SCHEMA public TO unifiedops_app;
GRANT SELECT ON tenants, agent_commands, revoked_agent_keys TO unifiedops_app;
GRANT SELECT, INSERT ON audit_log TO unifiedops_app;
GRANT SELECT, INSERT, DELETE, UPDATE(ip_address, status, approved_by, approved_at, last_heartbeat)
    ON agents TO unifiedops_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON users, organizations, user_organizations, api_keys,
    sessions, agent_inventory, inventory_assets, inventory_relationships, trivy_image_scans,
    trivy_image_sboms, trivy_image_exceptions, trivy_host_scans, services, service_restart_requests
    TO unifiedops_app;
REVOKE EXECUTE ON FUNCTION retire_agent_key(uuid,uuid,uuid,text,text) FROM PUBLIC, unifiedops_app;
COMMIT;
