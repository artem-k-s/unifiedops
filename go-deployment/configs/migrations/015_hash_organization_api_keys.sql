BEGIN;

ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS key_hash BYTEA;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_attribute
        WHERE attrelid = 'api_keys'::regclass AND attname = 'key' AND NOT attisdropped
    ) THEN
        UPDATE api_keys SET key_hash = sha256(convert_to(key, 'UTF8'));
        ALTER TABLE api_keys DROP COLUMN key;
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_attribute
        WHERE attrelid = 'api_keys'::regclass AND attname = 'expires_at' AND atttypid = 'timestamp'::regtype
    ) THEN
        ALTER TABLE api_keys
            ALTER COLUMN expires_at TYPE TIMESTAMPTZ USING expires_at AT TIME ZONE current_setting('TimeZone'),
            ALTER COLUMN last_used_at TYPE TIMESTAMPTZ USING last_used_at AT TIME ZONE current_setting('TimeZone');
    END IF;
END;
$$;

ALTER TABLE api_keys ALTER COLUMN key_hash SET NOT NULL;
ALTER TABLE api_keys DROP CONSTRAINT IF EXISTS api_keys_key_hash_check;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_key_hash_check CHECK (octet_length(key_hash) = 32);
CREATE UNIQUE INDEX IF NOT EXISTS idx_api_keys_key_hash ON api_keys(key_hash);

-- Retire the public bootstrap credential from older releases.
UPDATE api_keys SET status = 'revoked'
WHERE key_hash = decode('2ca4ab7b3b3d1089b69b17bda000b1e685154b04e46d70c95aca2d022afc4f4c', 'hex');

COMMIT;
