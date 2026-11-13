# Quick Start: Update Agents for API Key Authentication

## What Changed?
Agent endpoints now require API key authentication for security.

## Update Required
All agents must send API key in HTTP headers.

## Default API Key
```
aidevops_default_agent_key_change_me_in_production
```

## How to Update Agents

### Go Agent (infra-agent-go)

**Option 1: Environment Variable**
```bash
export AGENT_API_KEY="aidevops_default_agent_key_change_me_in_production"
```

**Option 2: Config File**
Add to agent config:
```yaml
api_key: "aidevops_default_agent_key_change_me_in_production"
```

**Code Changes Required:**
Add header to ALL HTTP requests:
```go
req.Header.Set("X-Agent-API-Key", apiKey)
// OR
req.Header.Set("Authorization", "Bearer " + apiKey)
```

### Test Connection
```bash
curl -H "X-Agent-API-Key: aidevops_default_agent_key_change_me_in_production" \
     http://localhost:8444/api/v1/agents/YOUR_AGENT_ID/commands/pending
```

**Expected:** JSON response (not HTML redirect to /login)

## Without API Key
```bash
curl http://localhost:8444/api/v1/agents/YOUR_AGENT_ID/commands/pending
```

**Error:**
```
HTTP/1.1 401 Unauthorized
unauthorized: missing API key
```

## Production Deployment

1. Generate new API key via Web UI (Admin → API Keys → Create)
2. Update agent config with new key
3. Restart agents
4. Revoke default key

## Troubleshooting

**Error: "unauthorized: missing API key"**
- Agent not sending header
- Check agent code/config

**Error: "unauthorized: invalid API key"**
- Wrong key
- Key revoked
- Check key in database

**Error: "invalid character '<' looking for beginning of value"**
- Still getting HTML redirect
- API key not being validated
- Check control plane logs

## Files to Modify

### infra-agent-linux
- `pkg/client/client.go` - Add API key to HTTP client
- `cmd/agent/main.go` - Load API key from config/env
- `config.yaml` - Add api_key field

### Agent Configuration Example
```go
type Config struct {
    ControlPlaneURL string `yaml:"control_plane_url"`
    APIKey          string `yaml:"api_key"`  // NEW
    AgentID         string `yaml:"agent_id"`
}

// HTTP Client
client := &http.Client{}
req, _ := http.NewRequest("GET", url, nil)
req.Header.Set("X-Agent-API-Key", config.APIKey)  // NEW
resp, _ := client.Do(req)
```

## Priority: HIGH
Agents will fail to communicate with control plane until updated!
