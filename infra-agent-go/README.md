# AI-DevOps Infra Agent (Go)

## Features

- ✅ CSR Generation (RSA 4096)
- ✅ Registration with Control Plane
- ✅ Identity management
- 🚧 mTLS connection
- 🚧 Heartbeat mechanism
- 🚧 Inventory collection
- 🚧 Component manager

## Build

```bash
# Download dependencies
go mod download

# Build
go build -o bin/infra-agent cmd/agent/main.go

# Run
./bin/infra-agent --config configs/agent.yaml
```

## Usage

### First Run (Registration)

```bash
# Agent will generate CSR and register
sudo ./bin/infra-agent --config /etc/infra-agent/agent.yaml
```

Output:
```
🚀 AI-DevOps Infra Agent starting...
🔑 Generating new CSR...
✅ CSR generated
📝 Registering with Control Plane...
✅ Registration sent. Agent ID: xxx (status: pending)
⏳ Waiting for admin approval...
```

### After Approval

Admin approves agent in Control Plane, agent receives certificate and starts normal operation.

## Configuration

See `configs/agent.yaml` for full configuration options.

## Status

🚧 **Work in Progress**

- [x] Project structure
- [x] Configuration loader
- [x] CSR generation (RSA 4096)
- [x] Identity management
- [x] Registration skeleton
- [ ] gRPC client
- [ ] mTLS connection
- [ ] Heartbeat loop
- [ ] Inventory collection
- [ ] Component manager
