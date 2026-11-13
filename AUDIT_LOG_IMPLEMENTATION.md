# 📝 Universal Audit Log Implementation

**Date:** 2026-11-12  
**Status:** ✅ Implemented

---

## 🎯 Goal

Replace specialized `activity_log` (service management only) with universal `audit_log` that tracks **ALL** system events:
- ✅ Authentication (login, logout, failed attempts)
- ✅ Page views & data access
- ✅ Command execution
- ✅ Service management (start, stop, restart)
- ✅ Configuration changes
- ✅ Agent lifecycle (approve, reject, delete)
- ✅ System events

**Key principle:** One append-only log for everything.

---

## 📊 Database Schema

### New Table: `audit_log`

```sql
CREATE TABLE audit_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Event metadata
    event_type VARCHAR(50) NOT NULL,  -- auth_login, service_control, command_execute, etc.
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Actor (who did it)
    actor VARCHAR(255) NOT NULL,      -- username, "system", agent_id
    ip_address INET,
    user_agent TEXT,
    
    -- Resource (what was affected)
    resource_type VARCHAR(50),        -- agent, service, config, command, user
    resource_id VARCHAR(255),
    resource_name VARCHAR(255),
    
    -- Action details
    action VARCHAR(100),              -- start, stop, restart, create, update, delete, view, execute
    status VARCHAR(50),               -- success, failed, pending
    message TEXT,
    error_details TEXT,
    
    -- Context
    agent_id UUID,                    -- which agent was involved
    tenant_id UUID,
    request_id VARCHAR(100),          -- for request tracing
    
    -- Metadata
    duration_ms INTEGER,
    metadata JSONB,                   -- flexible storage for extra data
    
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE SET NULL,
    FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
```

### Indexes

```sql
CREATE INDEX idx_audit_timestamp ON audit_log(timestamp DESC);
CREATE INDEX idx_audit_event_type_time ON audit_log(event_type, timestamp DESC);
CREATE INDEX idx_audit_actor ON audit_log(actor, timestamp DESC);
CREATE INDEX idx_audit_agent ON audit_log(agent_id, timestamp DESC) WHERE agent_id IS NOT NULL;
CREATE INDEX idx_audit_resource ON audit_log(resource_type, resource_id, timestamp DESC);
CREATE INDEX idx_audit_status ON audit_log(status, timestamp DESC);
```

### Event Types (Constraint)

```sql
CONSTRAINT check_event_type CHECK (
    event_type IN (
        'auth_login', 'auth_logout', 'auth_failed',
        'view_page', 'view_data',
        'command_execute',
        'service_control',
        'config_change',
        'agent_approve', 'agent_reject', 'agent_delete',
        'system_event'
    )
)
```

---

## 🔄 Migration

### Migration: `008_universal_audit_log.sql`

**Actions:**
1. Backup existing `activity_log` data
2. Drop old table
3. Create new `audit_log` table
4. Migrate old data (map to `service_control` event type)
5. Create optimized indexes
6. Create cleanup function (30-day retention)

**Data Migration:**
```sql
INSERT INTO audit_log (
    event_type, timestamp, actor, agent_id,
    resource_type, resource_id, resource_name,
    action, status, message, error_details, duration_ms
)
SELECT 
    'service_control' as event_type,
    executed_at as timestamp,
    executed_by as actor,
    agent_id,
    'service' as resource_type,
    service_id::TEXT as resource_id,
    service_name as resource_name,
    action,
    status,
    message,
    error_details,
    duration_ms
FROM activity_log_backup;
```

---

## 💻 Code Changes

### 1. Database Layer (`queries.go`)

**Old Structure:**
```go
type ActivityLog struct {
    ID           string
    AgentID      string
    ServiceID    *string
    ServiceName  string
    Action       string
    Status       string
    Message      string
    ExecutedBy   string
    ExecutedAt   time.Time
    DurationMs   *int
    ErrorDetails *string
    CreatedAt    time.Time
}
```

**New Structure:**
```go
type AuditLog struct {
    ID           string
    EventType    string                 // NEW: event classification
    Timestamp    time.Time              // renamed from ExecutedAt
    Actor        string                 // renamed from ExecutedBy
    IPAddress    *string                // NEW
    UserAgent    *string                // NEW
    ResourceType *string                // NEW: agent, service, config
    ResourceID   *string                // NEW
    ResourceName *string                // NEW
    Action       string
    Status       string
    Message      string
    ErrorDetails *string
    AgentID      *string                // now nullable
    TenantID     *string                // NEW
    RequestID    *string                // NEW: for tracing
    DurationMs   *int
    Metadata     map[string]interface{} // NEW: flexible JSONB
    CreatedAt    time.Time
}
```

**Functions:**
- `CreateActivityLog(log *AuditLog)` - updated signature
- `GetActivityLogsByAgent(agentID, limit)` - returns `[]AuditLog`
- `CreateAuditLog(log *AuditLog)` - alias for future

### 2. REST API (`handlers_services.go`)

**Before:**
```go
activityLog := &database.ActivityLog{
    AgentID:     service.AgentID,
    ServiceID:   &serviceID,
    ServiceName: service.Name,
    Action:      action,
    Status:      "pending",
    Message:     "Command sent to agent",
    ExecutedBy:  "web-ui",
}
```

**After:**
```go
auditLog := &database.AuditLog{
    EventType:    "service_control",
    Actor:        "web-ui",
    AgentID:      &service.AgentID,
    ResourceType: strPtr("service"),
    ResourceID:   &serviceID,
    ResourceName: &service.Name,
    Action:       action,
    Status:       "pending",
    Message:      "Command sent to agent",
}
```

### 3. Frontend (`agent-detail.html`)

**Updated Fields:**
- `log.executed_at` → `log.timestamp`
- `log.service_name` → `log.resource_name`
- `log.executed_by` → `log.actor`

**Fallback:**
```javascript
x-text="log.resource_name || log.event_type"
```

---

## 📋 Usage Examples

### Service Control Event
```json
{
  "event_type": "service_control",
  "timestamp": "2026-11-12T14:30:00Z",
  "actor": "web-ui",
  "ip_address": "192.168.1.100",
  "resource_type": "service",
  "resource_id": "abc-123",
  "resource_name": "nginx",
  "action": "restart",
  "status": "success",
  "message": "Service restarted successfully",
  "agent_id": "agent-uuid",
  "duration_ms": 1234
}
```

### Authentication Event (Future)
```json
{
  "event_type": "auth_login",
  "timestamp": "2026-11-12T14:30:00Z",
  "actor": "john@example.com",
  "ip_address": "192.168.1.100",
  "user_agent": "Mozilla/5.0...",
  "action": "login",
  "status": "success",
  "message": "User logged in successfully"
}
```

### Command Execution (Future)
```json
{
  "event_type": "command_execute",
  "timestamp": "2026-11-12T14:30:00Z",
  "actor": "admin",
  "agent_id": "agent-uuid",
  "resource_type": "command",
  "resource_id": "cmd-uuid",
  "action": "execute",
  "status": "success",
  "message": "Command executed: df -h",
  "duration_ms": 523,
  "metadata": {
    "command": "df -h",
    "exit_code": 0
  }
}
```

### Page View (Future)
```json
{
  "event_type": "view_page",
  "timestamp": "2026-11-12T14:30:00Z",
  "actor": "john@example.com",
  "ip_address": "192.168.1.100",
  "resource_type": "page",
  "resource_name": "/agents",
  "action": "view",
  "status": "success",
  "message": "Viewed agents page"
}
```

---

## 🔍 Query Examples

### Get all events for specific agent
```sql
SELECT * FROM audit_log 
WHERE agent_id = 'agent-uuid' 
ORDER BY timestamp DESC 
LIMIT 100;
```

### Get all service control events
```sql
SELECT * FROM audit_log 
WHERE event_type = 'service_control' 
ORDER BY timestamp DESC;
```

### Get failed actions
```sql
SELECT * FROM audit_log 
WHERE status = 'failed' 
ORDER BY timestamp DESC;
```

### Get actions by specific user
```sql
SELECT * FROM audit_log 
WHERE actor = 'admin' 
ORDER BY timestamp DESC;
```

### Get all events for specific resource
```sql
SELECT * FROM audit_log 
WHERE resource_type = 'service' 
  AND resource_id = 'service-uuid' 
ORDER BY timestamp DESC;
```

---

## 🧹 Maintenance

### Automatic Cleanup (30-day retention)

```sql
-- Cleanup function
SELECT cleanup_old_audit_logs();  -- default 30 days
SELECT cleanup_old_audit_logs(90); -- custom retention

-- Schedule with pg_cron (optional)
SELECT cron.schedule(
    'cleanup-audit-logs', 
    '0 2 * * *',  -- daily at 2 AM
    'SELECT cleanup_old_audit_logs()'
);
```

---

## 🎯 Next Steps

### Phase 1: Authentication Logging
- [ ] Log user login/logout
- [ ] Log failed auth attempts
- [ ] Track session creation

### Phase 2: View Logging
- [ ] Log page access
- [ ] Log data retrieval (agents, services list)
- [ ] Track search queries

### Phase 3: Command Logging
- [ ] Log all command executions
- [ ] Include command text & exit code in metadata

### Phase 4: Config Changes
- [ ] Log agent approval/rejection
- [ ] Log settings changes
- [ ] Log user role changes

### Phase 5: UI Enhancements
- [ ] Audit log viewer page
- [ ] Filter by event type
- [ ] Export to CSV/JSON
- [ ] Real-time log stream (WebSocket)

---

## 🎉 Benefits

1. **Comprehensive Auditing** - All actions in one place
2. **Compliance Ready** - Full audit trail for regulations
3. **Security Monitoring** - Detect suspicious activities
4. **Troubleshooting** - See who did what when
5. **Performance Analytics** - Track operation durations
6. **Flexible Metadata** - JSONB for custom data
7. **Efficient Queries** - Optimized indexes
8. **Auto-Cleanup** - Prevent unbounded growth

---

**Status:** ✅ **Migration Complete** - Universal audit log operational!