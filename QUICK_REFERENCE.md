# 🚀 QUICK REFERENCE: Agent API Key Authentication

## 📋 Current Status
- ✅ Control Plane: API key auth working
- ✅ Windows Agent: Updated & working
- ⚠️ Linux Agent: Binary ready, needs deployment

## 🔑 Default API Key
```
aidevops_default_agent_key_change_me_in_production
```

## 🖥️ Windows Agent (Working)
```powershell
$env:AGENT_API_KEY = "aidevops_default_agent_key_change_me_in_production"
.\infra-agent.exe -grpc localhost:9444
```

## 🐧 Linux Agent (Deploy New Binary)

### 1. Build (on Windows):
```powershell
cd d:/project/ai-devops/infra-agent-go
$env:GOOS='linux'; $env:GOARCH='amd64'
go build -o bin/infra-agent-linux ./cmd/agent
```

### 2. Transfer to Linux:
```bash
scp bin/infra-agent-linux user@otus:/tmp/
```

### 3. Deploy on Linux:
```bash
sudo systemctl stop infra-agent
sudo cp /tmp/infra-agent-linux /usr/local/bin/infra-agent-linux
sudo chmod +x /usr/local/bin/infra-agent-linux

# Edit service file
sudo nano /etc/systemd/system/infra-agent.service
# Add: Environment="AGENT_API_KEY=aidevops_default_agent_key_change_me_in_production"

sudo systemctl daemon-reload
sudo systemctl start infra-agent
journalctl -u infra-agent -f
```

## 🌐 Web UI (Admin)

### Access:
```
URL: http://localhost:8444/api-keys
Login: admin / admin123
```

### Create Production Key:
1. Click "Create New API Key"
2. Name: "Production Agents"
3. Click "Generate"
4. **COPY KEY IMMEDIATELY**
5. Update agents with new key
6. Revoke default key

## ✅ Success Indicators
```
✅ Synced X services to Control Plane
💓 Heartbeat OK: ok
📤 Result sent for command
```

## ❌ Failure Indicators
```
⚠️  Failed to sync services: 401 Unauthorized
Failed to fetch pending commands: server returned 401
```

## 📁 Key Files Modified
- `infra-agent-go/internal/commands/processor.go` - API key in headers
- `infra-agent-go/internal/discovery/discovery.go` - API key in headers

## 📚 Documentation
- `DEPLOY_LINUX_AGENT.md` - Full deployment guide
- `LINUX_AGENT_UPDATE.md` - Code changes explained
- `API_KEY_MANAGEMENT_UI_GUIDE.md` - Web UI usage
- `PROJECT_COMPLETE_SUMMARY.md` - Complete overview

## 🔒 Security Checklist
- [ ] Linux agent deployed with API key
- [ ] Both agents working (no 401 errors)
- [ ] Production API keys created via Web UI
- [ ] Agents updated with production keys
- [ ] Default key revoked
- [ ] Web admin password changed

---
**Next:** Deploy Linux agent → Verify both working → Generate prod keys → Revoke default
