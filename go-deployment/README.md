# 🚀 AI-DevOps Platform - Go Deployment

## Quick Start

### 1. Build and Start
```bash
cd d:/project/ai-devops/go-deployment
docker-compose up -d --build
```

### 2. Check Status
```bash
docker-compose ps
docker-compose logs -f control-plane
```

### 3. Access Services
- **Go Control Plane HTTP**: http://localhost:8444
- **Go Control Plane gRPC**: localhost:9444
- **Prometheus**: http://localhost:9091
- **Grafana**: http://localhost:3001
- **PostgreSQL**: localhost:5433

### 4. Test
```bash
curl http://localhost:8444/health
```

---

## Services

- **postgres** - PostgreSQL 15
- **redis** - Redis 7
- **control-plane** - Go Control Plane (HTTP + gRPC)
- **prometheus** - Metrics
- **grafana** - Dashboards

---

## Default Credentials

**PostgreSQL**:
- User: aidevops
- Password: aidevops_pass_123
- Database: aidevops

**Grafana**:
- User: admin
- Password: admin_change_me

---

## Commands

```bash
# Start
docker-compose up -d

# Rebuild
docker-compose up -d --build

# Logs
docker-compose logs -f control-plane

# Stop
docker-compose down

# Full cleanup
docker-compose down -v
```

---

## Next Steps

1. Test Go Control Plane
2. Connect Go Agent
3. Add Web UI
4. Test end-to-end

---

**Status**: Ready to deploy! 🚀
