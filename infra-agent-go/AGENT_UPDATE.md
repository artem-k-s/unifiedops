# URGENT: Agent Update Instructions

## Windows Agent (infra-agent-go)

### Build
```powershell
cd d:/project/ai-devops/infra-agent-go
go build -o infra-agent.exe ./cmd/agent
```

### Set API Key
```powershell
$env:AGENT_API_KEY = "aidevops_default_agent_key_change_me_in_production"
```

### Run
```powershell
.\infra-agent.exe -grpc localhost:9444
```

## Linux Agent (infra-agent-linux)

### Update Code
Same changes needed in:
- Command processor (fetch/send commands)
- Service discovery (sync services)

### Set API Key
```bash
export AGENT_API_KEY="aidevops_default_agent_key_change_me_in_production"
```

### Restart Service
```bash
sudo systemctl restart infra-agent
# Or if running manually:
./infra-agent-linux -grpc 10.10.10.1:9444
```

## Verify
Check logs for:
- ✅ "Synced X services to Control Plane" (not 401)
- ✅ "Result sent for command X" (not 401)
- ✅ "Heartbeat OK: ok"

## Production
After testing with default key, generate production key via Web UI and update agents.
