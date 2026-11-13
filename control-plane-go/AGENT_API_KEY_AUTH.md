# Agent API Key Authentication

## Overview
Agents now use API Key authentication to securely communicate with the Control Plane.

## Default API Key
```
aidevops_default_agent_key_change_me_in_production
```

⚠️ **ВАЖНО**: Измените этот ключ в production!

## Agent Configuration

Агентам нужно отправлять API key в header каждого запроса:

### Option 1: Custom Header
```bash
X-Agent-API-Key: aidevops_default_agent_key_change_me_in_production
```

### Option 2: Authorization Bearer
```bash
Authorization: Bearer aidevops_default_agent_key_change_me_in_production
```

## Protected Endpoints

Следующие endpoints теперь требуют API key:
- `GET /api/v1/agents/{id}/commands/pending`
- `POST /api/v1/agents/{id}/services/sync`
- `POST /api/v1/commands/{commandId}/result`

## API Key Management (Admin Only)

### List All API Keys
```bash
GET /api/v1/api-keys
Authorization: <session_cookie>
```

Response:
```json
[
  {
    "id": "uuid",
    "tenant_id": "uuid",
    "key": "ak_aBcD...xyz",  // masked for security
    "name": "Production Agent Key",
    "description": "API key for production agents",
    "status": "active",
    "created_by": "uuid",
    "created_at": "2026-11-12T13:00:00Z",
    "last_used_at": "2026-11-12T13:45:00Z"
  }
]
```

### Create New API Key
```bash
POST /api/v1/api-keys
Authorization: <session_cookie>
Content-Type: application/json

{
  "name": "Production Agent Key",
  "description": "API key for production environment agents"
}
```

Response:
```json
{
  "id": "uuid",
  "tenant_id": "uuid",
  "key": "ak_aBcDeFgHiJkLmNoPqRsTuVwXyZ123456",  // full key shown only once!
  "name": "Production Agent Key",
  "description": "API key for production environment agents",
  "status": "active",
  "created_by": "uuid",
  "created_at": "2026-11-12T14:00:00Z"
}
```

⚠️ **IMPORTANT**: Save the full API key immediately - it won't be shown again!

### Revoke API Key
```bash
DELETE /api/v1/api-keys/{id}
Authorization: <session_cookie>
```

Response: `204 No Content`

## Security Features

1. **Constant-time comparison** - Prevents timing attacks
2. **Secure random generation** - Cryptographically secure 32-byte keys
3. **Key masking** - Keys are masked in list responses
4. **Status tracking** - Track active/revoked keys
5. **Last used tracking** - Monitor key usage
6. **Expiration support** - Optional expiration dates

## Database Schema

```sql
CREATE TABLE api_keys (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    key VARCHAR(255) UNIQUE NOT NULL,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    expires_at TIMESTAMP,
    created_by UUID,
    created_at TIMESTAMP NOT NULL,
    last_used_at TIMESTAMP
);
```

## Agent Integration

Agents должны быть обновлены для отправки API key в каждом запросе:

### Go Example
```go
client := &http.Client{}
req, _ := http.NewRequest("GET", "http://control-plane:8444/api/v1/agents/{id}/commands/pending", nil)
req.Header.Set("X-Agent-API-Key", "aidevops_default_agent_key_change_me_in_production")
resp, _ := client.Do(req)
```

### cURL Example
```bash
curl -H "X-Agent-API-Key: aidevops_default_agent_key_change_me_in_production" \
     http://localhost:8444/api/v1/agents/{id}/commands/pending
```

## Migration Steps

1. ✅ Create `api_keys` table
2. ✅ Insert default API key
3. 🔄 Update agents to send API key
4. 🔄 Test agent connectivity
5. ⚠️ Change default key in production
6. ⚠️ Revoke old/unused keys regularly

## Error Responses

### Missing API Key
```
HTTP/1.1 401 Unauthorized
unauthorized: missing API key
```

### Invalid API Key
```
HTTP/1.1 401 Unauthorized
unauthorized: invalid API key
```

## Best Practices

1. **Rotate keys regularly** - Create new keys and revoke old ones
2. **One key per environment** - Dev, staging, production each have their own
3. **Monitor last_used_at** - Detect unused or compromised keys
4. **Set expiration dates** - For temporary access
5. **Never commit keys to git** - Use environment variables
6. **Revoke immediately if compromised** - Better safe than sorry

## Future Enhancements

- [ ] Key rotation automation
- [ ] Per-agent API keys with rate limiting
- [ ] Webhook notifications for key usage
- [ ] IP whitelisting per key
- [ ] Audit log for key operations
- [ ] TLS client certificates as alternative
