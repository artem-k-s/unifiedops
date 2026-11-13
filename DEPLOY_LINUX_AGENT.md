# Deploy Updated Linux Agent

## Build (on Windows)

```powershell
cd d:/project/ai-devops/infra-agent-go

# Set cross-compilation for Linux
$env:GOOS = "linux"
$env:GOARCH = "amd64"

# Build
go build -o bin/infra-agent-linux ./cmd/agent

# Check result
ls bin/infra-agent-linux
```

## Transfer to Linux Server

### Option 1: SCP
```powershell
scp d:/project/ai-devops/infra-agent-go/bin/infra-agent-linux user@otus:/tmp/
```

### Option 2: USB/Network Share
Copy `bin/infra-agent-linux` to Linux server

## Deploy on Linux

```bash
# Stop current agent
sudo systemctl stop infra-agent

# Backup old binary
sudo cp /usr/local/bin/infra-agent-linux /usr/local/bin/infra-agent-linux.backup

# Install new binary
sudo cp /tmp/infra-agent-linux /usr/local/bin/infra-agent-linux
sudo chmod +x /usr/local/bin/infra-agent-linux

# Set API key (choose one method)

# Method 1: Systemd service file
sudo nano /etc/systemd/system/infra-agent.service
# Add line:
# Environment="AGENT_API_KEY=aidevops_default_agent_key_change_me_in_production"

# Method 2: Environment file
echo 'AGENT_API_KEY=aidevops_default_agent_key_change_me_in_production' | sudo tee /etc/environment.d/agent.conf

# Reload and restart
sudo systemctl daemon-reload
sudo systemctl start infra-agent

# Check status
sudo systemctl status infra-agent

# Watch logs
journalctl -u infra-agent -f
```

## Expected Output

### Success
```
✅ Agent registered: e15ff533-0bc8-4d5c-ac5d-a404e0986aa5
📦 Discovered 165 services
✅ Synced 165 services to Control Plane
💓 Heartbeat OK: ok
```

### Failure (if API key not set)
```
⚠️  Using default API key. Set AGENT_API_KEY environment variable!
⚠️  Failed to sync services: 401 Unauthorized
```

## Verify API Key is Set

```bash
# Check if service has environment variable
sudo systemctl show infra-agent | grep AGENT_API_KEY

# Or check running process
ps aux | grep infra-agent
cat /proc/$(pgrep infra-agent)/environ | tr '\0' '\n' | grep AGENT_API_KEY
```

## Systemd Service File Example

`/etc/systemd/system/infra-agent.service`:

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
RestartSec=10

[Install]
WantedBy=multi-user.target
```

## Troubleshooting

### Still getting 401
```bash
# Check if binary is updated
/usr/local/bin/infra-agent-linux -version

# Check API key is set
echo $AGENT_API_KEY

# Restart with debug
sudo systemctl restart infra-agent
journalctl -u infra-agent -n 100
```

### Binary not executable
```bash
sudo chmod +x /usr/local/bin/infra-agent-linux
```

### Service won't start
```bash
# Check service file syntax
sudo systemctl status infra-agent

# Check binary exists
ls -la /usr/local/bin/infra-agent-linux

# Try running manually
sudo /usr/local/bin/infra-agent-linux -grpc 10.10.10.1:9444
```

## Quick Commands

```bash
# Build on Windows
cd d:/project/ai-devops/infra-agent-go; $env:GOOS='linux'; $env:GOARCH='amd64'; go build -o bin/infra-agent-linux ./cmd/agent

# Transfer
scp bin/infra-agent-linux user@otus:/tmp/

# Deploy on Linux
sudo systemctl stop infra-agent && \
sudo cp /tmp/infra-agent-linux /usr/local/bin/infra-agent-linux && \
sudo chmod +x /usr/local/bin/infra-agent-linux && \
sudo systemctl start infra-agent

# Watch logs
journalctl -u infra-agent -f
```

---

**After deployment, both Windows and Linux agents will work with API key authentication!**
