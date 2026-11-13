# Phase 3: Multi-tenant Foundation - Detailed Specification

**Duration:** 2 months (8 weeks)
**Status:** In Progress
**Priority:** CRITICAL

## Goals

By end of Phase 3, you will have:
1. Multi-tenant platform (separate clients/organizations)
2. Remote command execution from browser
3. Service discovery and management
4. Real-time status updates with health indicators
5. Production-ready system for own MSP use

**Time Savings:** ~60% reduction in routine tasks (no SSH for common operations)

---

## Week 1-2: Multi-tenancy Core

### Database Migration

**File:** `go-deployment/configs/migrations/003_organizations.sql`

```sql
-- Create organizations table
CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Create default organization for existing agents
INSERT INTO organizations (id, name) VALUES 
    ('00000000-0000-0000-0000-000000000000', 'Default Organization');

-- Add organization_id to agents table
ALTER TABLE agents 
    ADD COLUMN organization_id UUID 
    REFERENCES organizations(id) 
    DEFAULT '00000000-0000-0000-0000-000000000000'
    NOT NULL;

-- Create index for faster queries
CREATE INDEX idx_agents_organization_id ON agents(organization_id);

-- Enable Row Level Security
ALTER TABLE agents ENABLE ROW LEVEL SECURITY;

-- Create RLS policy
CREATE POLICY tenant_isolation ON agents
    USING (organization_id = current_setting('app.current_organization_id', true)::UUID);

-- Similar RLS for activity log
ALTER TABLE agent_activity_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_activity ON agent_activity_log
    USING (agent_id IN (
        SELECT id FROM agents 
        WHERE organization_id = current_setting('app.current_organization_id', true)::UUID
    ));
```

### Database Layer

**File:** `control-plane-go/internal/database/queries.go`

```go
type Organization struct {
    ID        string    `json:"id"`
    Name      string    `json:"name"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
}

// ListOrganizations returns all organizations
func (db *Database) ListOrganizations(ctx context.Context) ([]Organization, error) {
    query := `SELECT id, name, created_at, updated_at FROM organizations ORDER BY name`
    rows, err := db.Pool.Query(ctx, query)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var orgs []Organization
    for rows.Next() {
        var org Organization
        if err := rows.Scan(&org.ID, &org.Name, &org.CreatedAt, &org.UpdatedAt); err != nil {
            return nil, err
        }
        orgs = append(orgs, org)
    }
    return orgs, nil
}

// CreateOrganization creates new organization
func (db *Database) CreateOrganization(ctx context.Context, name string) (*Organization, error) {
    query := `
        INSERT INTO organizations (name) 
        VALUES ($1) 
        RETURNING id, name, created_at, updated_at
    `
    var org Organization
    err := db.Pool.QueryRow(ctx, query, name).Scan(
        &org.ID, &org.Name, &org.CreatedAt, &org.UpdatedAt,
    )
    return &org, err
}

// GetOrganization returns organization by ID
func (db *Database) GetOrganization(ctx context.Context, id string) (*Organization, error) {
    query := `SELECT id, name, created_at, updated_at FROM organizations WHERE id = $1`
    var org Organization
    err := db.Pool.QueryRow(ctx, query, id).Scan(
        &org.ID, &org.Name, &org.CreatedAt, &org.UpdatedAt,
    )
    if err != nil {
        return nil, err
    }
    return &org, nil
}

// SetOrganizationContext sets RLS context for queries
func (db *Database) SetOrganizationContext(ctx context.Context, orgID string) error {
    _, err := db.Pool.Exec(ctx, fmt.Sprintf("SET app.current_organization_id = '%s'", orgID))
    return err
}
```

### REST API Endpoints

**File:** `control-plane-go/internal/api/rest/rest.go`

```go
// Add to routes
r.Get("/organizations", api.listOrganizations)
r.Post("/organizations", api.createOrganization)
r.Get("/organizations/{id}", api.getOrganization)
r.Get("/organizations/{id}/agents", api.getOrganizationAgents)
```

**File:** `control-plane-go/internal/api/rest/handlers_organizations.go` (new)

```go
package rest

import (
    "encoding/json"
    "net/http"
    "github.com/go-chi/chi/v5"
)

func (api *API) listOrganizations(w http.ResponseWriter, r *http.Request) {
    orgs, err := api.db.ListOrganizations(r.Context())
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    json.NewEncoder(w).Encode(map[string]interface{}{"data": orgs})
}

func (api *API) createOrganization(w http.ResponseWriter, r *http.Request) {
    var req struct {
        Name string `json:"name"`
    }
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    
    org, err := api.db.CreateOrganization(r.Context(), req.Name)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    json.NewEncoder(w).Encode(map[string]interface{}{"data": org})
}

func (api *API) getOrganization(w http.ResponseWriter, r *http.Request) {
    id := chi.URLParam(r, "id")
    org, err := api.db.GetOrganization(r.Context(), id)
    if err != nil {
        http.Error(w, err.Error(), http.StatusNotFound)
        return
    }
    json.NewEncoder(w).Encode(map[string]interface{}{"data": org})
}

func (api *API) getOrganizationAgents(w http.ResponseWriter, r *http.Request) {
    orgID := chi.URLParam(r, "id")
    
    // Set RLS context
    if err := api.db.SetOrganizationContext(r.Context(), orgID); err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    
    agents, err := api.db.ListAgents(r.Context())
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    json.NewEncoder(w).Encode(map[string]interface{}{"data": agents})
}
```

### UI Changes

**File:** `control-plane-go/templates/pages/dashboard.html`

Add organization selector before agent list:

```html
<div class="row mb-3">
    <div class="col-md-4">
        <select class="form-select" x-model="currentOrg" @change="loadAgents()">
            <option value="">All Organizations</option>
            <template x-for="org in organizations" :key="org.id">
                <option :value="org.id" x-text="org.name"></option>
            </template>
        </select>
    </div>
</div>
```

Update JavaScript:

```javascript
function dashboard() {
    return {
        organizations: [],
        currentOrg: '',
        agents: [],
        
        init() {
            this.loadOrganizations();
            this.loadAgents();
            setInterval(() => this.loadAgents(), 10000);
        },
        
        async loadOrganizations() {
            const res = await fetch('/api/v1/organizations');
            const data = await res.json();
            this.organizations = data.data || [];
        },
        
        async loadAgents() {
            let url = '/api/v1/agents';
            if (this.currentOrg) {
                url = `/api/v1/organizations/${this.currentOrg}/agents`;
            }
            const res = await fetch(url);
            const data = await res.json();
            this.agents = data.data || [];
        }
    }
}
```

### Acceptance Criteria

- [ ] Migration applied successfully
- [ ] Can create organizations via API
- [ ] Can list organizations via API
- [ ] UI shows organization selector
- [ ] Filtering agents by organization works
- [ ] Existing agents belong to "Default Organization"
- [ ] RLS policies prevent cross-tenant access

---

## Week 3-4: Command Execution

### gRPC Protocol Update

**File:** `api/proto/agent.proto` (or control-plane-go/api/proto/)

```protobuf
service AgentService {
    rpc RegisterAgent(AgentInfo) returns (RegistrationResponse);
    rpc SendHeartbeat(HeartbeatRequest) returns (HeartbeatResponse);
    rpc ExecuteCommand(CommandRequest) returns (CommandResponse);
}

message CommandRequest {
    string command = 1;
    int32 timeout = 2; // seconds
}

message CommandResponse {
    int32 exit_code = 1;
    string stdout = 2;
    string stderr = 3;
    string error = 4;
}
```

Regenerate Go code:
```bash
cd control-plane-go
protoc --go_out=. --go-grpc_out=. api/proto/agent.proto
```

### Agent Implementation

**File:** `infra-agent-go/internal/executor/executor.go` (new)

```go
package executor

import (
    "bytes"
    "context"
    "os/exec"
    "runtime"
    "time"
)

type Result struct {
    ExitCode int
    Stdout   string
    Stderr   string
    Error    string
}

func Execute(command string, timeout int) *Result {
    ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
    defer cancel()
    
    var cmd *exec.Cmd
    if runtime.GOOS == "windows" {
        cmd = exec.CommandContext(ctx, "powershell", "-Command", command)
    } else {
        cmd = exec.CommandContext(ctx, "sh", "-c", command)
    }
    
    var stdout, stderr bytes.Buffer
    cmd.Stdout = &stdout
    cmd.Stderr = &stderr
    
    err := cmd.Run()
    
    result := &Result{
        Stdout: stdout.String(),
        Stderr: stderr.String(),
    }
    
    if err != nil {
        if exitErr, ok := err.(*exec.ExitError); ok {
            result.ExitCode = exitErr.ExitCode()
        } else {
            result.Error = err.Error()
            result.ExitCode = -1
        }
    }
    
    return result
}
```

**File:** `infra-agent-go/cmd/agent/main.go`

Add ExecuteCommand handler to gRPC server implementation.

### Control Plane API

**File:** `control-plane-go/internal/api/rest/handlers_agents.go`

```go
func (api *API) executeCommand(w http.ResponseWriter, r *http.Request) {
    agentID := chi.URLParam(r, "id")
    
    var req struct {
        Command string `json:"command"`
        Timeout int    `json:"timeout"`
    }
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    
    if req.Timeout == 0 || req.Timeout > 300 {
        req.Timeout = 30 // default 30s, max 5min
    }
    
    // Call agent via gRPC
    result, err := api.grpcServer.ExecuteCommandOnAgent(r.Context(), agentID, req.Command, req.Timeout)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    
    // Log to audit (future: separate audit table)
    api.db.LogAgentActivity(r.Context(), agentID, "command_executed", req.Command, map[string]interface{}{
        "exit_code": result.ExitCode,
    })
    
    json.NewEncoder(w).Encode(map[string]interface{}{"data": result})
}
```

Add route:
```go
r.Post("/agents/{id}/execute", api.executeCommand)
```

### UI Widget

**File:** `control-plane-go/templates/pages/agent-detail.html`

Add after Activity Log section:

```html
<div class="row mt-4">
    <div class="col-md-12">
        <div class="stat-card" x-data="commandExecutor()">
            <h5><i class="fas fa-terminal"></i> Execute Command</h5>
            <div class="mb-3">
                <textarea 
                    x-model="command" 
                    class="form-control" 
                    rows="3" 
                    placeholder="systemctl status nginx">
                </textarea>
            </div>
            <button @click="execute()" class="btn btn-primary" :disabled="executing">
                <span x-show="!executing">Execute</span>
                <span x-show="executing">Executing...</span>
            </button>
            
            <template x-if="result">
                <div class="mt-3">
                    <div class="alert" :class="result.exit_code === 0 ? 'alert-success' : 'alert-danger'">
                        Exit Code: <span x-text="result.exit_code"></span>
                    </div>
                    <pre class="bg-light p-3" x-show="result.stdout" x-text="result.stdout"></pre>
                    <pre class="bg-danger text-white p-3" x-show="result.stderr" x-text="result.stderr"></pre>
                </div>
            </template>
        </div>
    </div>
</div>

<script>
function commandExecutor() {
    return {
        command: '',
        result: null,
        executing: false,
        
        async execute() {
            if (!this.command.trim()) return;
            
            this.executing = true;
            this.result = null;
            
            try {
                const res = await fetch('/api/v1/agents/' + agentId + '/execute', {
                    method: 'POST',
                    headers: {'Content-Type': 'application/json'},
                    body: JSON.stringify({
                        command: this.command,
                        timeout: 30
                    })
                });
                const data = await res.json();
                this.result = data.data;
            } catch (err) {
                alert('Error: ' + err.message);
            } finally {
                this.executing = false;
            }
        }
    }
}
</script>
```

### Acceptance Criteria

- [ ] Proto regenerated successfully
- [ ] Agent executes commands
- [ ] Control Plane API works
- [ ] UI shows command executor
- [ ] Can run `systemctl status nginx`
- [ ] Output displayed correctly
- [ ] Commands logged to activity

---

## Week 5-6: Service Discovery & Management

### Agent Service Discovery

**File:** `infra-agent-go/internal/services/discovery.go` (new)

```go
package services

import (
    "os/exec"
    "runtime"
    "strings"
)

type Service struct {
    Name    string `json:"name"`
    Status  string `json:"status"` // running, stopped, failed
    Enabled bool   `json:"enabled"`
    Type    string `json:"type"` // systemd, docker
}

func DiscoverServices() []Service {
    if runtime.GOOS == "linux" {
        return discoverSystemd()
    }
    return []Service{}
}

func discoverSystemd() []Service {
    cmd := exec.Command("systemctl", "list-units", "--type=service", "--all", "--no-pager", "--no-legend", "--plain")
    output, err := cmd.Output()
    if err != nil {
        return []Service{}
    }
    
    services := []Service{}
    lines := strings.Split(string(output), "\n")
    
    for _, line := range lines {
        line = strings.TrimSpace(line)
        if line == "" {
            continue
        }
        
        fields := strings.Fields(line)
        if len(fields) < 4 {
            continue
        }
        
        name := strings.TrimSuffix(fields[0], ".service")
        status := "stopped"
        if strings.Contains(strings.ToLower(line), "running") {
            status = "running"
        } else if strings.Contains(strings.ToLower(line), "failed") {
            status = "failed"
        }
        
        services = append(services, Service{
            Name:    name,
            Status:  status,
            Type:    "systemd",
            Enabled: true,
        })
    }
    
    return services
}
```

Update agent registration to include services:

**File:** `infra-agent-go/cmd/agent/main.go`

```go
import "github.com/ai-devops/infra-agent-go/internal/services"

// In RegisterAgent
discoveredServices := services.DiscoverServices()
// Convert to proto and send
```

### Database Schema

**File:** `go-deployment/configs/migrations/004_services.sql`

```sql
CREATE TABLE agent_services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL,
    enabled BOOLEAN DEFAULT true,
    service_type VARCHAR(50) NOT NULL,
    last_updated TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(agent_id, name)
);

CREATE INDEX idx_agent_services_agent_id ON agent_services(agent_id);
```

### Control Plane API

**File:** `control-plane-go/internal/database/queries.go`

```go
type Service struct {
    ID          string    `json:"id"`
    AgentID     string    `json:"agent_id"`
    Name        string    `json:"name"`
    Status      string    `json:"status"`
    Enabled     bool      `json:"enabled"`
    ServiceType string    `json:"service_type"`
    LastUpdated time.Time `json:"last_updated"`
}

func (db *Database) SaveServices(ctx context.Context, agentID string, services []Service) error {
    // Delete old services
    _, err := db.Pool.Exec(ctx, "DELETE FROM agent_services WHERE agent_id = $1", agentID)
    if err != nil {
        return err
    }
    
    // Insert new services
    for _, svc := range services {
        query := `
            INSERT INTO agent_services (agent_id, name, status, enabled, service_type)
            VALUES ($1, $2, $3, $4, $5)
        `
        _, err := db.Pool.Exec(ctx, query, agentID, svc.Name, svc.Status, svc.Enabled, svc.ServiceType)
        if err != nil {
            return err
        }
    }
    return nil
}

func (db *Database) GetAgentServices(ctx context.Context, agentID string) ([]Service, error) {
    query := `SELECT id, agent_id, name, status, enabled, service_type, last_updated 
              FROM agent_services WHERE agent_id = $1 ORDER BY name`
    rows, err := db.Pool.Query(ctx, query, agentID)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var services []Service
    for rows.Next() {
        var svc Service
        err := rows.Scan(&svc.ID, &svc.AgentID, &svc.Name, &svc.Status, &svc.Enabled, &svc.ServiceType, &svc.LastUpdated)
        if err != nil {
            return nil, err
        }
        services = append(services, svc)
    }
    return services, nil
}
```

**File:** `control-plane-go/internal/api/rest/handlers_agents.go`

```go
func (api *API) getAgentServices(w http.ResponseWriter, r *http.Request) {
    agentID := chi.URLParam(r, "id")
    services, err := api.db.GetAgentServices(r.Context(), agentID)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    json.NewEncoder(w).Encode(map[string]interface{}{"data": services})
}

func (api *API) controlService(w http.ResponseWriter, r *http.Request) {
    agentID := chi.URLParam(r, "id")
    serviceName := chi.URLParam(r, "service")
    action := chi.URLParam(r, "action") // start, stop, restart
    
    command := fmt.Sprintf("systemctl %s %s", action, serviceName)
    result, err := api.grpcServer.ExecuteCommandOnAgent(r.Context(), agentID, command, 30)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    
    api.db.LogAgentActivity(r.Context(), agentID, "service_"+action, serviceName, nil)
    
    json.NewEncoder(w).Encode(map[string]interface{}{"data": result})
}
```

Add routes:
```go
r.Get("/agents/{id}/services", api.getAgentServices)
r.Post("/agents/{id}/services/{service}/{action}", api.controlService)
```

### UI

**File:** `control-plane-go/templates/pages/agent-detail.html`

Add before Command Execution section:

```html
<div class="row mt-4">
    <div class="col-md-12">
        <div class="stat-card" x-data="serviceManager()">
            <h5><i class="fas fa-cogs"></i> Services</h5>
            <table class="table">
                <thead>
                    <tr>
                        <th>Service</th>
                        <th>Status</th>
                        <th>Type</th>
                        <th>Actions</th>
                    </tr>
                </thead>
                <tbody>
                    <template x-for="service in services" :key="service.id">
                        <tr>
                            <td x-text="service.name"></td>
                            <td>
                                <span class="badge" 
                                      :class="{
                                          'bg-success': service.status === 'running',
                                          'bg-danger': service.status === 'stopped',
                                          'bg-warning': service.status === 'failed'
                                      }" 
                                      x-text="service.status">
                                </span>
                            </td>
                            <td x-text="service.service_type"></td>
                            <td>
                                <button @click="control(service.name, 'start')" class="btn btn-sm btn-success">Start</button>
                                <button @click="control(service.name, 'stop')" class="btn btn-sm btn-danger">Stop</button>
                                <button @click="control(service.name, 'restart')" class="btn btn-sm btn-warning">Restart</button>
                            </td>
                        </tr>
                    </template>
                </tbody>
            </table>
            <div x-show="services.length === 0" class="text-center text-muted py-4">
                No services discovered
            </div>
        </div>
    </div>
</div>

<script>
function serviceManager() {
    return {
        services: [],
        
        init() {
            this.load();
        },
        
        async load() {
            const res = await fetch('/api/v1/agents/' + agentId + '/services');
            const data = await res.json();
            this.services = data.data || [];
        },
        
        async control(name, action) {
            if (!confirm(`${action} service ${name}?`)) return;
            
            await fetch(`/api/v1/agents/${agentId}/services/${name}/${action}`, {
                method: 'POST'
            });
            
            setTimeout(() => this.load(), 2000);
        }
    }
}
</script>
```

### Acceptance Criteria

- [ ] Agent discovers systemd services
- [ ] Services stored in database
- [ ] Can list services via API
- [ ] UI shows services table
- [ ] Can start/stop/restart services
- [ ] Service actions logged

---

## Week 7-8: Real-time Updates & Polish

### WebSocket Implementation

**File:** `control-plane-go/internal/api/rest/websocket.go` (new)

```go
package rest

import (
    "github.com/gorilla/websocket"
    "net/http"
)

var upgrader = websocket.Upgrader{
    CheckOrigin: func(r *http.Request) bool {
        return true // TODO: check origin in production
    },
}

func (api *API) websocketHandler(w http.ResponseWriter, r *http.Request) {
    conn, err := upgrader.Upgrade(w, r, nil)
    if err != nil {
        return
    }
    defer conn.Close()
    
    // Subscribe to events
    eventChan := make(chan interface{}, 100)
    api.eventBus.Subscribe("agent.*", eventChan)
    defer api.eventBus.Unsubscribe(eventChan)
    
    for event := range eventChan {
        if err := conn.WriteJSON(event); err != nil {
            break
        }
    }
}
```

Add route:
```go
r.Get("/ws", api.websocketHandler)
```

### Event Bus (simple implementation)

**File:** `control-plane-go/internal/events/bus.go` (new)

```go
package events

import "sync"

type EventBus struct {
    subscribers map[chan interface{}]bool
    mu          sync.RWMutex
}

func NewEventBus() *EventBus {
    return &EventBus{
        subscribers: make(map[chan interface{}]bool),
    }
}

func (eb *EventBus) Subscribe(pattern string, ch chan interface{}) {
    eb.mu.Lock()
    defer eb.mu.Unlock()
    eb.subscribers[ch] = true
}

func (eb *EventBus) Unsubscribe(ch chan interface{}) {
    eb.mu.Lock()
    defer eb.mu.Unlock()
    delete(eb.subscribers, ch)
    close(ch)
}

func (eb *EventBus) Publish(eventType string, data interface{}) {
    eb.mu.RLock()
    defer eb.mu.RUnlock()
    
    event := map[string]interface{}{
        "type": eventType,
        "data": data,
    }
    
    for ch := range eb.subscribers {
        select {
        case ch <- event:
        default:
            // Skip if channel full
        }
    }
}
```

Publish events on heartbeat, status changes, etc.

### Health Status Logic

**File:** `control-plane-go/static/js/custom.js`

```javascript
function getAgentHealth(agent) {
    if (agent.status === 'inactive') {
        return 'critical';
    }
    
    // Get latest metrics (from agent or cache)
    const cpu = agent.cpu_usage || 0;
    const memory = agent.memory_usage_percent || 0;
    const disk = agent.disk_usage_percent || 0;
    
    if (cpu > 90 || memory > 90 || disk > 95) {
        return 'critical';
    }
    
    if (cpu > 70 || memory > 80 || disk > 85) {
        return 'warning';
    }
    
    return 'healthy';
}
```

### Color-coded UI

**File:** `control-plane-go/static/css/custom.css`

```css
.agent-card.critical {
    border-left: 4px solid #dc3545;
}

.agent-card.warning {
    border-left: 4px solid #ffc107;
}

.agent-card.healthy {
    border-left: 4px solid #28a745;
}

.health-indicator {
    display: inline-block;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    margin-right: 8px;
}

.health-indicator.critical {
    background-color: #dc3545;
}

.health-indicator.warning {
    background-color: #ffc107;
}

.health-indicator.healthy {
    background-color: #28a745;
}
```

Update agent cards in dashboard to include health class.

### Acceptance Criteria

- [ ] WebSocket connection established
- [ ] Events published on heartbeat
- [ ] UI receives real-time updates
- [ ] Health status calculated correctly
- [ ] Agent cards color-coded
- [ ] Dashboard updates without refresh

---

## Testing Plan

### Manual Testing Checklist

**Multi-tenancy:**
- [ ] Create 3 organizations
- [ ] Install agents in each organization
- [ ] Verify agents filtered by organization
- [ ] Verify RLS prevents cross-tenant access

**Command Execution:**
- [ ] Execute `ls -la` on Linux agent
- [ ] Execute `systemctl status nginx`
- [ ] Verify output displayed correctly
- [ ] Verify command logged in activity

**Service Management:**
- [ ] View service list
- [ ] Stop nginx
- [ ] Start nginx
- [ ] Restart nginx
- [ ] Verify service actions logged

**Real-time:**
- [ ] Stop agent, verify status changes to inactive
- [ ] Start agent, verify status changes to active
- [ ] Verify dashboard updates without refresh
- [ ] Verify health indicators correct

---

## Deployment

```bash
# 1. Apply migrations
docker-compose exec postgres psql -U aidevops -d aidevops -f /migrations/003_organizations.sql
docker-compose exec postgres psql -U aidevops -d aidevops -f /migrations/004_services.sql

# 2. Rebuild control plane
docker-compose build control-plane
docker-compose up -d control-plane

# 3. Rebuild agents
cd infra-agent-go
go build -o bin/infra-agent cmd/agent/main.go

# 4. Restart agents
# ... deploy to servers
```

---

## Success Metrics

By end of Phase 3:
- ✅ Managing 3+ organizations (real clients)
- ✅ 10+ agents across organizations
- ✅ Executing 20+ commands/day from browser
- ✅ Restarting services without SSH (80% time saved)
- ✅ Using daily for MSP work (dogfooding)

---

**Next Phase:** Scale infrastructure for 1000+ agents