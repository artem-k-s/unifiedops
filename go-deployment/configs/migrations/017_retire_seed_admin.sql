BEGIN;

WITH retired AS (
    UPDATE users SET status = 'inactive', password_hash = '!retired-bootstrap', updated_at = NOW()
    WHERE tenant_id = '00000000-0000-0000-0000-000000000001'
      AND username = 'admin' AND role = 'admin'
      AND sha256(convert_to(password_hash, 'UTF8')) = decode('1ea28dd00d8ff84d140ec36a273c51873950f0dbd6b151b4692c465ba08a43fc', 'hex')
    RETURNING id
)
DELETE FROM sessions WHERE user_id IN (SELECT id FROM retired);

COMMIT;
