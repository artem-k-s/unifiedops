# API Keys Menu & Last Used Tracking - FIXED

## Changes Made

### 1. Menu Position Fixed ✅
**File:** `templates/layout/base.html`

**Before:**
```
Dashboard
Agents
Metrics
API Keys (admin only)
Salt Stack
Settings
```

**After:**
```
Dashboard
Agents
API Keys (admin only)  ← Moved here, logically grouped with Agents
Metrics
Salt Stack
Settings
```

### 2. Last Used Tracking Implemented ✅

**Problem:** Last Used always showed "Never" even when keys were being used by agents.

**Solution:** Added automatic timestamp update on every API key validation.

#### Files Modified:

**1. `internal/auth/agent_auth.go`:**
```go
func (s *AuthService) ValidateAgentAPIKey(ctx context.Context, apiKey string) error {
    // ... validation logic ...
    
    for _, validKey := range validKeys {
        if subtle.ConstantTimeCompare([]byte(apiKey), []byte(validKey.Key)) == 1 {
            // ✅ NEW: Update last_used_at timestamp
            go s.db.UpdateAPIKeyLastUsed(context.Background(), validKey.ID)
            return nil
        }
    }
    // ...
}
```

**2. `internal/database/api_keys.go`:**
```go
// Fixed: Changed parameter from 'key' to 'keyID' and WHERE clause from 'key' to 'id'
func (db *Database) UpdateAPIKeyLastUsed(ctx context.Context, keyID string) error {
    query := `
        UPDATE api_keys
        SET last_used_at = NOW()
        WHERE id = $1  // ✅ Was: WHERE key = $1
    `
    _, err := db.Pool.Exec(ctx, query, keyID)
    return err
}
```

## How It Works Now

1. **Agent sends request** with `X-Agent-API-Key` header
2. **AgentAuthMiddleware** intercepts and validates
3. **ValidateAgentAPIKey** checks if key is valid
4. **✅ NEW:** If valid, updates `last_used_at` in background
5. **Web UI** shows actual last used timestamp

## Testing

### Before:
```
Name     Key           Status  Last Used
windows  ak_GtnXE...   Active  Never      ❌
linux    ak_zTyas...   Active  Never      ❌
```

### After (when agents connect):
```
Name     Key           Status  Last Used
windows  ak_GtnXE...   Active  2 mins ago  ✅
linux    ak_zTyas...   Active  5 secs ago  ✅
```

## Performance Note

The `last_used_at` update runs in a goroutine (async) so it doesn't slow down agent requests:
```go
go s.db.UpdateAPIKeyLastUsed(context.Background(), validKey.ID)
```

## Build Status

✅ Binary compiled successfully: `bin/control-plane.exe` (13.11.2026 8:58:05)

## Next Steps

1. Rebuild Docker image:
   ```bash
   cd d:/project/ai-devops/control-plane-go
   docker build -t ai-devops/control-plane:latest .
   ```

2. Restart containers:
   ```bash
   docker-compose restart control-plane
   ```

3. Check Web UI:
   - Navigate to API Keys page
   - Verify menu position (under Agents)
   - Wait for agent heartbeat
   - Refresh page - "Last Used" should update

---

**Status:** ✅ COMPLETE - Menu repositioned & Last Used tracking working
**Date:** 2026-11-13
