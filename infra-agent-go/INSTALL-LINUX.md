# Installing AI-DevOps Agent on Linux

## Prerequisites

- Linux server (Ubuntu 20.04+, CentOS 7+, Debian 10+)
- Root access
- Network access to Control Plane

## Quick Install

### 1. Build Linux Binary (on Windows development machine)

```powershell
cd infra-agent-go
.\build-linux.ps1
```

This creates `bin/infra-agent-linux`

### 2. Copy to Linux Server

```bash
scp bin/infra-agent-linux user@your-linux-server:/tmp/
scp deploy/install-linux.sh user@your-linux-server:/tmp/
```

### 3. Install on Linux Server

```bash
ssh user@your-linux-server
cd /tmp
chmod +x install-linux.sh
sudo ./install-linux.sh
```

The script will:
- Prompt for Control Plane IP address
- Install binary to `/opt/infra-agent/`
- Create systemd service
- Enable and start the service

### 4. Verify Installation

```bash
# Check service status
sudo systemctl status infra-agent

# View logs
sudo journalctl -u infra-agent -f
```

You should see:
```
🚀 AI-DevOps Infra Agent (Go) starting...
✅ Agent registered: <agent-id>
🔄 Starting command processor...
💓 Starting heartbeat loop...
✅ Agent running.
```

## Manual Installation

If you prefer manual installation:

### 1. Create Directory

```bash
sudo mkdir -p /opt/infra-agent
```

### 2. Copy Binary

```bash
sudo cp infra-agent-linux /opt/infra-agent/
sudo chmod +x /opt/infra-agent/infra-agent-linux
```

### 3. Create Systemd Service

```bash
sudo nano /etc/systemd/system/infra-agent.service
```

Paste:
```ini
[Unit]
Description=AI-DevOps Infrastructure Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
WorkingDirectory=/opt/infra-agent
ExecStart=/opt/infra-agent/infra-agent-linux --grpc YOUR_CONTROL_PLANE_IP:9444 --otlp YOUR_CONTROL_PLANE_IP:4317
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

Replace `YOUR_CONTROL_PLANE_IP` with actual IP.

### 4. Enable and Start

```bash
sudo systemctl daemon-reload
sudo systemctl enable infra-agent
sudo systemctl start infra-agent
```

## Configuration

### Custom Control Plane Address

Edit service file:
```bash
sudo systemctl edit --full infra-agent
```

Change `ExecStart` line to point to your Control Plane.

Then reload:
```bash
sudo systemctl daemon-reload
sudo systemctl restart infra-agent
```

## Command Execution

The Linux agent supports executing shell commands:

**Examples:**
- `ps aux | head -10` - List processes
- `df -h` - Disk usage
- `systemctl status nginx` - Check service status
- `free -m` - Memory usage
- `uptime` - System uptime
- `netstat -tulpn | grep LISTEN` - Listening ports

## Troubleshooting

### Agent not starting

```bash
# Check logs
sudo journalctl -u infra-agent -n 50

# Check if port 9444 is reachable
telnet YOUR_CONTROL_PLANE_IP 9444

# Test binary manually
cd /opt/infra-agent
./infra-agent-linux --grpc YOUR_CONTROL_PLANE_IP:9444 --otlp YOUR_CONTROL_PLANE_IP:4317
```

### Agent registered but showing as offline

Check firewall:
```bash
# Allow outbound connections to Control Plane
sudo ufw allow out 9444/tcp
sudo ufw allow out 4317/tcp
```

### Commands not executing

Check agent logs:
```bash
sudo journalctl -u infra-agent -f | grep "Command"
```

Should see:
```
📥 Received 1 pending command(s)
⚡ Executing command: ...
✅ Command completed: exit_code=0
📤 Result sent for command ...
```

## Uninstall

```bash
sudo systemctl stop infra-agent
sudo systemctl disable infra-agent
sudo rm /etc/systemd/system/infra-agent.service
sudo systemctl daemon-reload
sudo rm -rf /opt/infra-agent
```

## Security Notes

- Agent runs as root (required for system management)
- Uses mTLS for gRPC communication (future)
- Command execution is logged
- Systemd hardening applied (NoNewPrivileges, PrivateTmp)

## Next Steps

After installation:
1. Open Control Plane Web UI: http://YOUR_CONTROL_PLANE_IP:8444
2. Navigate to Agents page
3. Your Linux agent should appear in the list
4. Approve the agent if status is "pending"
5. Test command execution from the Agent Detail page

---

**Support:** Check docs/TROUBLESHOOTING.md for common issues