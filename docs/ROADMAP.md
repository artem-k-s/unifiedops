# UnifiedOps — историческая дорожная карта

> Историческая дорожная карта от 11 декабря 2024 года. Актуальный этап и статусы функций опубликованы в [карте возможностей](FEATURES.md). План UnifiedOps ведётся в [Memory Bank](../memory-bank/ROADMAP.md).

> **Стратегия 2027:** действующий план — [ROADMAP_V2.md](ROADMAP_V2.md) (TO-BE): этапы M0–M3, профили установки,
> модель трудозатрат и критерии допуска. Этот документ сохранён как исторический.

## 📊 Project Overview

**Type:** SaaS (MSP-focused) + Self-hosted option
**Target:** Managed Service Providers managing multiple clients
**Current Status:** Phase 2 complete, starting Phase 3
**Developer:** Solo (bootstrap), planning team expansion
**Market:** Russia (initially), expand globally later

## 🎪 Business Model

### Target Users
- **Primary:** MSP companies (Managed Service Providers)
- **Secondary:** Large enterprises (self-hosted)
- **End Users:** IT administrators, DevOps, SRE teams

### Pricing Strategy
- **Free Tier:** 5 agents
- **Pro:** Unlimited agents, monthly billing
- **Enterprise:** Custom pricing + dedicated infrastructure

### Key Differentiators
1. **Open Source Core** - transparency, community
2. **AI-First** - automated incident resolution
3. **All-in-One** - replaces 5-7 tools
4. **Multi-tenant by Design** - MSP-ready from day 1
5. **Compliance-Ready** - audit log, encryption, RBAC

## 🏗️ Technical Architecture

### Tech Stack

**Backend:**
- Language: Go 1.21+
- API: gRPC (agents) + REST (web/integrations)
- Database: PostgreSQL 15+ with Row Level Security (RLS)
- Cache: Redis 7+
- Message Queue: NATS (Phase 4)
- Metrics: VictoriaMetrics (Phase 4), Prometheus (current)
- Logs: Loki (future)
- Tracing: Jaeger

**Frontend:**
- Framework: Alpine.js (lightweight, no build step)
- CSS: Bootstrap 5
- Real-time: WebSocket
- Terminal: xterm.js (for shell access)

**Agent:**
- Language: Go (cross-platform)
- Protocol: gRPC with mTLS (Phase 3)
- Telemetry: OpenTelemetry (OTLP)
- Service Discovery: systemd (Linux), WMI (Windows - future)

**Infrastructure:**
- Development: Docker Compose
- Production: Kubernetes (Phase 4)
- Deployment: Helm charts
- CI/CD: GitHub Actions

### Multi-tenancy Architecture

**Strategy:** Shared database + PostgreSQL RLS
**Why:** Simpler operations for MVP, cost-effective
**Future:** Hybrid (shared + dedicated DB for enterprise)

```
Schema:
organizations (tenants)
  ├── users (staff, clients)
  ├── agents (servers, devices)
  ├── services (discovered services on agents)
  ├── activity_log (events)
  └── audit_log (who did what)
```

**RLS Implementation:**
```sql
SET app.current_organization_id = '{org_id}';
-- All queries automatically filtered by organization_id
```

## 🗺️ Development Roadmap

### ✅ Phase 1: Foundation (COMPLETE)
- Architecture documentation
- API specifications
- Protocol Buffers definitions
- Database schema
- Docker Compose environment

### ✅ Phase 2: Core MVP (COMPLETE)
- Agent registration & heartbeat
- Activity log
- Agent status detection
- OpenTelemetry metrics
- Web UI Dashboard
- Agent detail page
- REST API

### 🚀 Phase 3: Multi-tenant Foundation (CURRENT - 2 months)

#### Week 1-2: Multi-tenancy Core
- Organizations table
- Organization CRUD API
- UI organization selector
- PostgreSQL RLS policies
- Migrate existing agents

#### Week 3-4: Command Execution
- gRPC ExecuteCommand RPC
- Agent command executor
- Control Plane execution API
- UI command widget
- Command audit log

#### Week 5-6: Service Discovery & Management
- systemd service discovery
- Service storage in DB
- Service control API (start/stop/restart)
- UI service management
- Service action audit

#### Week 7-8: Real-time Updates & Polish
- WebSocket event streaming
- Health status logic (green/yellow/red)
- Color-coded UI
- Real-time status updates
- Performance optimization

**Deliverables:**
- Multi-tenant platform (separate clients)
- Remote command execution
- Service management
- Live status updates
- Production-ready for own MSP use

### 📋 Phase 4: Scale Infrastructure (Months 3-4)
- VictoriaMetrics migration
- NATS message bus
- Load balancing
- Horizontal scaling
- HA setup (PostgreSQL replication, Redis Sentinel)
- Load testing (1000+ agents)

### 💰 Phase 5: Billing & Metering (Months 5-6)
- Usage metering
- Plan limits enforcement
- Stripe integration
- Self-service signup
- Usage dashboard

### 🔐 Phase 6: RBAC & Advanced Auth (Months 7-8)
- Keycloak integration
- Fine-grained permissions
- Role management UI
- SAML/OIDC/LDAP
- MFA support
- Approval workflows

### 🤖 Phase 7: AI Integration (Months 9-12)
- LLM gateway (Ollama + cloud options)
- Predictive analytics
- Automated remediation
- Config generation
- HolmesGPT integration
- AI action audit

### 🔍 Phase 8: SIEM & Security (Months 13-16)
- Log aggregation (Loki)
- Security event correlation
- Anomaly detection
- Threat intelligence
- Compliance reports

### 🎫 Phase 9: Ticketing & CRM (Months 17-20)
- GLPI integration
- User context lookup
- Ticket creation
- Asset management
- SLA tracking

### 🖥️ Phase 10: Client Agent (Months 21-24)
- Desktop agent (tray app)
- User self-service
- Remote assistance
- DLP features
- Endpoint security

## 🎯 Success Criteria

### Phase 3:
- ✅ 3+ organizations
- ✅ 10+ agents across organizations
- ✅ Command execution working
- ✅ Service restart without SSH
- ✅ Using daily for MSP work

### Phase 4:
- ✅ 100+ agents stable
- ✅ <1s dashboard load
- ✅ Horizontal scaling proven

### Phase 5:
- ✅ First paying customer
- ✅ $1k+ MRR

### Long-term:
- 🎯 1000+ agents
- 🎯 10+ paying customers
- 🎯 $10k+ MRR
- 🎯 Team of 3-5 developers
- 🎯 SOC2 compliant

## 📝 License

**Open Source Core:** Apache 2.0
**SaaS Service:** Proprietary

---
**Last Updated:** 2024-12-11
**Version:** Phase 3 Kickoff
