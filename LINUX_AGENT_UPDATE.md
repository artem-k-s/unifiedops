# Linux Agent Update Instructions

## Files to Modify

### 1. Command Processor
**File:** `internal/commands/processor.go`

**Changes needed:**
```go
// Add to imports
import "os"

// Update struct
type Processor struct {
    agentID      string
    serverURL    string
    pollInterval time.Duration
    apiKey       string  // ADD THIS
}

// Update NewProcessor
func NewProcessor(agentID, serverURL string) *Processor {
    apiKey := os.Getenv("AGENT_API_KEY")
    if apiKey == "" {
        apiKey = "aidevops_default_agent_key_change_me_in_production"
        log.Println("⚠️  Using default API key. Set AGENT_API_KEY environment variable!")
    }
    
    return &Processor{
        agentID:      agentID,
        serverURL:    serverURL,
        pollInterval: 10 * time.Second,
        apiKey:       apiKey,  // ADD THIS
    }
}

// Update fetchPendingCommands - add header
func (p *Processor) fetchPendingCommands(ctx context.Context) ([]Command, error) {
    url := fmt.Sprintf("%s/api/v1/agents/%s/commands/pending", p.serverURL, p.agentID)
    
    req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
    if err != nil {
        return nil, err
    }
    
    req.Header.Set("X-Agent-API-Key", p.apiKey)  // ADD THIS LINE
    
    // ... rest of function
}

// Update sendResult - add header
func (p *Processor) sendResult(ctx context.Context, commandID string, result *executor.Result) {
    // ... create request ...
    
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("X-Agent-API-Key", p.apiKey)  // ADD THIS LINE
    
    // ... rest of function
}
```

### 2. Service Discovery
**File:** `internal/discovery/discovery.go`

**Changes needed:**
```go
// Add to imports
import "os"

// Update SyncServices - add header
func SyncServices(agentID, serverURL string, services []Service) error {
    url := fmt.Sprintf("%s/api/v1/agents/%s/services/sync", serverURL, agentID)

    jsonData, err := json.Marshal(services)
    if err != nil {
        return err
    }

    req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
    if err != nil {
        return err
    }
    req.Header.Set("Content-Type", "application/json")
    
    // ADD THESE LINES
    apiKey := getAPIKey()
    req.Header.Set("X-Agent-API-Key", apiKey)

    // ... rest of function
}

// ADD THIS FUNCTION
func getAPIKey() string {
    apiKey := os.Getenv("AGENT_API_KEY")
    if apiKey == "" {
        return "aidevops_default_agent_key_change_me_in_production"
    }
    return apiKey
}
```

## Build Linux Agent

```bash
cd /path/to/infra-agent-linux
go build -o infra-agent-linux ./cmd/agent
```

## Deploy

### Option 1: Environment Variable
```bash
export AGENT_API_KEY="aidevops_default_agent_key_change_me_in_production"
sudo systemctl restart infra-agent
```

### Option 2: Systemd Service File
Edit `/etc/systemd/system/infra-agent.service`:

```ini
[Unit]
Description=AI-DevOps Infrastructure Agent
After=network.target

[Service]
Type=simple
User=root
Environment="AGENT_API_KEY=aidevops_default_agent_key_change_me_in_production"
ExecStart=/usr/local/bin/infra-agent-linux -grpc 10.10.10.1:9444
Restart=always

[Install]
WantedBy=multi-user.target
```

Reload and restart:
```bash
sudo systemctl daemon-reload
sudo systemctl restart infra-agent
```

### Option 3: Config File (if agent supports it)
Add to agent config file:
```yaml
api_key: "aidevops_default_agent_key_change_me_in_production"
```

## Verify

Check logs:
```bash
journalctl -u infra-agent -f
```

Expected:
```
✅ Synced 165 services to Control Plane
💓 Heartbeat OK: ok
```

Should NOT see:
```
⚠️  Failed to sync services: 401 Unauthorized
```

## Quick Commands

```bash
# Set key
export AGENT_API_KEY="aidevops_default_agent_key_change_me_in_production"

# Check if set
echo $AGENT_API_KEY

# Restart service
sudo systemctl restart infra-agent

# Check status
sudo systemctl status infra-agent

# View logs
journalctl -u infra-agent -n 50 -f
```

---

**Same changes as Windows agent - just apply to Linux codebase!**
