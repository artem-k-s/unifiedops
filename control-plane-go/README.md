# AI-DevOps Control Plane (Go)

## Build

```bash
# Download dependencies
go mod download

# Build
go build -o bin/control-plane cmd/server/main.go

# Run
./bin/control-plane
```

## Development

```bash
# Run with hot reload
go run cmd/server/main.go
```

## Environment Variables

```bash
DATABASE_URL=postgresql://aidevops:pass@localhost:5432/aidevops
REDIS_URL=redis://:pass@localhost:6379/0
HTTP_PORT=8443
GRPC_PORT=9443
JWT_SECRET=your-secret-key
```

## Docker

```bash
docker build -t ai-devops/control-plane:latest .
docker run -p 8443:8443 -p 9443:9443 ai-devops/control-plane:latest
```

## Status

🚧 **Work in Progress**

- [x] Project structure
- [x] Database connection
- [x] REST API skeleton
- [x] gRPC server skeleton
- [ ] JWT authentication
- [ ] Certificate signing
- [ ] Agent management
- [ ] Job management
