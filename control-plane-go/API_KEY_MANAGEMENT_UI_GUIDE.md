# API Key Management Web UI - Complete Guide

## Overview
Admin users can now manage API keys through the Web UI instead of using hardcoded default keys.

## Access
**URL:** `http://localhost:8444/api-keys`  
**Required Role:** Admin only

## Features

### 1. View All API Keys
- See all active and revoked keys
- View last used timestamp
- Keys are masked for security (shows only first 8 and last 4 chars)

### 2. Create New API Key
- Click "Create New API Key" button
- Enter name (required) and description (optional)
- Secure 32-byte key generated automatically
- **⚠️ KEY SHOWN ONLY ONCE!** - Copy immediately

### 3. Revoke API Key
- Click "Revoke" button next to active key
- Confirmation required
- Agents using revoked key will receive 401 errors

## Step-by-Step: Replace Default Key

### 1. Login as Admin
```
http://localhost:8444/login
Username: admin
Password: admin123
```

### 2. Navigate to API Keys
Click "API Keys" in the sidebar (admin only)

### 3. Create Production Key
1. Click "Create New API Key"
2. Name: "Production Agents"
3. Description: "API key for production environment"
4. Click "Generate"
5. **COPY THE KEY IMMEDIATELY** - it won't be shown again!

### 4. Update Agents
```powershell
# Windows
$env:AGENT_API_KEY = "ak_your_new_generated_key_here"

# Linux
export AGENT_API_KEY="ak_your_new_generated_key_here"
```

### 5. Restart Agents
```powershell
# Windows
.\infra-agent.exe -grpc localhost:9444

# Linux
sudo systemctl restart infra-agent
```

### 6. Verify in Logs
```
✅ Synced 301 services to Control Plane
💓 Heartbeat OK: ok
```

### 7. Revoke Default Key
1. Find "Default Agent API Key" in the list
2. Click "Revoke"
3. Confirm

## UI Screenshots (Expected)

### Main Page
```
┌─────────────────────────────────────────────────┐
│ API Keys Management         [Create New API Key]│
├─────────────────────────────────────────────────┤
│ Name            Key         Status   Last Used   │
├─────────────────────────────────────────────────┤
│ Default Agent   aidevops... Active   Never       │
│ API Key                                [Revoke]  │
│                                                   │
│ Production      ak_aBcD...  Active   2 mins ago  │
│ Agents                                [Revoke]   │
└─────────────────────────────────────────────────┘
```

### After Creating Key
```
┌─────────────────────────────────────────────────┐
│ ⚠️ New API Key Created                          │
│ IMPORTANT: Save this key now!                   │
│                                                   │
│ ak_aBcDeFgHiJkLmNoPqRsTuVwXyZ12345678901234567  │
│                                        [Copy]    │
└─────────────────────────────────────────────────┘
```

## Security Best Practices

### DO:
✅ Create separate keys per environment (dev, staging, prod)  
✅ Revoke unused or old keys regularly  
✅ Monitor "Last Used" column for suspicious activity  
✅ Copy new keys to secure password manager  
✅ Update agents immediately after creating new keys  
✅ Revoke default key in production  

### DON'T:
❌ Share keys between environments  
❌ Commit keys to git repositories  
❌ Store keys in plaintext files  
❌ Leave default key active in production  
❌ Create keys without description  

## Key Format
```
ak_<base64-encoded-32-bytes>
```

Example: `ak_xYz123AbC456DeF789GhI012JkL345MnO678PqR901StU234VwX567==`

## Troubleshooting

### "Forbidden" Error
- Not logged in as admin
- Solution: Login with admin account

### Can't See "API Keys" in Sidebar
- User role is not admin
- Solution: Contact admin to change your role

### Agent Still Getting 401
- Using old/revoked key
- Solution: Generate new key and update agent config

### Lost Generated Key
- Keys shown only once at creation
- Solution: Revoke old key, create new one

## Database

Keys stored in `api_keys` table:
```sql
SELECT name, status, created_at, last_used_at 
FROM api_keys 
ORDER BY created_at DESC;
```

## API Endpoints (for reference)

Web UI uses these endpoints:
- `GET /api-keys` - Display page
- `POST /api-keys/create` - Create new key
- `POST /api-keys/{id}/revoke` - Revoke key

Agents use:
- Protected endpoints require `X-Agent-API-Key` header
- Validated against active keys in database

## Migration from Default Key

**Phase 1: Add New Key (No Downtime)**
1. Create production key via UI
2. Update some agents with new key
3. Test connectivity

**Phase 2: Roll Out**
1. Update remaining agents
2. Monitor logs

**Phase 3: Cleanup**
1. Verify all agents using new key
2. Revoke default key

## Future Enhancements
- [ ] Key expiration dates
- [ ] Per-agent keys with tracking
- [ ] Rate limiting per key
- [ ] Webhook notifications
- [ ] IP whitelisting
- [ ] Audit log for key operations

---

**Status:** ✅ Implemented and Ready
**Date:** 2026-11-12
**Version:** v2.1 - API Key Management UI
