# ✅ Linux Agent - Ready for Deployment

## 🎯 What's Ready:

### 1. ✅ Cross-Platform Code
- Executor supports both PowerShell (Windows) and sh (Linux)
- Runtime detection: `runtime.GOOS`
- Same codebase for both platforms

### 2. ✅ Linux Binary Build
- Build script: `build-linux.ps1`
- Cross-compilation from Windows to Linux
- Output: `bin/infra-agent-linux` (~30MB)

### 3. ✅ Installation Tools
- **Automated installer:** `deploy/install-linux.sh`
  - Creates `/opt/infra-agent/`
  - Installs systemd service
  - Prompts for Control Plane IP
  - Enables and starts service
  
- **Manual service file:** `deploy/systemd/infra-agent.service`
  - Systemd unit file
  - Auto-restart on failure
  - Journal logging
  - Security hardening

### 4. ✅ Documentation
- **INSTALL-LINUX.md** - Complete installation guide
  - Quick install steps
  - Manual installation
  - Configuration
  - Troubleshooting
  - Command examples

---

## 🚀 How to Deploy:

### On Windows (Build)

```powershell
cd infra-agent-go

# Set environment for Linux cross-compilation
$env:GOOS='linux'
$env:GOARCH='amd64'

# Build
go build -o bin/infra-agent-linux cmd/agent/main.go
```

### Transfer to Linux

```bash
scp bin/infra-agent-linux user@linux-server:/tmp/
scp deploy/install-linux.sh user@linux-server:/tmp/
```

### On Linux (Install)

```bash
cd /tmp
chmod +x install-linux.sh
sudo ./install-linux.sh
```

Enter Control Plane IP when prompted.

---

## 📋 Features (Same as Windows):

✅ **Registration** - Auto-registers with Control Plane
✅ **Heartbeat** - 30-second heartbeat (configurable)
✅ **Command Execution** - Executes shell commands
✅ **Command Polling** - Checks for pending commands every 10s
✅ **Result Reporting** - Sends stdout/stderr/exit_code back
✅ **Telemetry** - OpenTelemetry metrics and tracing
✅ **Activity Logging** - All actions logged
✅ **Auto-restart** - Systemd restarts on failure

---

## 🔧 Linux Command Examples:

From Web UI, you can execute:

```bash
# System info
uname -a
cat /etc/os-release
uptime
free -m
df -h

# Process management
ps aux | head -10
top -b -n 1 | head -20

# Services
systemctl status nginx
systemctl list-units --type=service --state=running

# Network
netstat -tulpn | grep LISTEN
ss -tulpn
ip addr show

# Logs
journalctl -u nginx -n 50
tail -n 50 /var/log/syslog

# Package management
apt list --installed | head -10  # Debian/Ubuntu
yum list installed | head -10    # CentOS/RHEL

# Docker (if installed)
docker ps
docker images
```

---

## 🔐 Security:

- Agent runs as root (required for system management)
- Systemd hardening enabled:
  - `NoNewPrivileges=true`
  - `PrivateTmp=true`
- All commands logged in Activity Log
- Future: mTLS for gRPC communication

---

## 📊 Monitoring:

### View Logs
```bash
sudo journalctl -u infra-agent -f
```

### Service Status
```bash
sudo systemctl status infra-agent
```

### Check Registration
```bash
sudo journalctl -u infra-agent | grep "registered"
```

Should show:
```
✅ Agent registered: <uuid>
```

---

## 🧪 Testing:

1. **Deploy to test VM:**
   - Ubuntu 20.04/22.04
   - CentOS 7/8
   - Debian 10/11

2. **Verify registration:**
   - Check Web UI
   - Agent should appear in agents list

3. **Test command execution:**
   - Execute: `uname -a`
   - Check result in Web UI
   - Verify in agent logs

4. **Check telemetry:**
   - Metrics endpoint should show Linux system metrics
   - CPU, memory, disk, network

---

## 🎯 Production Checklist:

- [ ] Binary compiled for Linux
- [ ] Transferred to target server
- [ ] Installation script executed
- [ ] Service running (systemctl status)
- [ ] Agent appears in Web UI
- [ ] Agent status: active (green)
- [ ] Test command executed successfully
- [ ] Logs showing heartbeat
- [ ] Metrics being collected
- [ ] Firewall rules configured (if needed)

---

## 📁 File Structure on Linux:

```
/opt/infra-agent/
└── infra-agent-linux          # Main binary (~30MB)

/etc/systemd/system/
└── infra-agent.service         # Systemd service file

/var/log/journal/               # Logs (via journald)
```

---

## 🔄 Updates:

To update agent:

```bash
# Stop service
sudo systemctl stop infra-agent

# Replace binary
sudo cp new-infra-agent-linux /opt/infra-agent/infra-agent-linux
sudo chmod +x /opt/infra-agent/infra-agent-linux

# Start service
sudo systemctl start infra-agent
```

---

## ✅ Status: READY FOR DEPLOYMENT

Linux agent is **production-ready** with same functionality as Windows agent.

**Next:** Deploy to your Linux infrastructure and manage from single Control Plane!

---

**See:** `INSTALL-LINUX.md` for detailed installation instructions