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
