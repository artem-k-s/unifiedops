# Tech Context - Технический стек

## 🛠️ Backend

### Go 1.26
- Основной язык разработки
- Высокая производительность
- Нативная поддержка concurrency

### Библиотеки

**HTTP Router:**
- `github.com/go-chi/chi/v5` - легковесный router
- Поддержка middleware
- Path parameters

**Database:**
- `github.com/jackc/pgx/v5` - PostgreSQL driver
- Connection pooling
- Prepared statements

**Authentication:**
- `golang.org/x/crypto/bcrypt` - хеширование паролей
- Session-based auth через cookies

**Observability:**
- `go.opentelemetry.io/otel` - OpenTelemetry SDK
- `go.opentelemetry.io/contrib/instrumentation` - auto-instrumentation
- Distributed tracing

**UUID:**
- `github.com/google/uuid` - генерация UUID

## 🗄️ Database

### PostgreSQL 15
- Основная БД
- Поддержка JSONB
- UUID primary keys
- Foreign keys с CASCADE

**Подключение:**
```
Host: localhost:5433
Database: aidevops
User: aidevops
Password: aidevops_pass_123
```

**Важные индексы:**
```sql
CREATE INDEX idx_agents_tenant_id ON agents(tenant_id);
CREATE INDEX idx_agents_organization_id ON agents(organization_id);
CREATE INDEX idx_user_organizations_user_id ON user_organizations(user_id);
```

### Redis 7 (planned)
- Кэширование сессий
- Rate limiting
- Job queue

## 📊 Monitoring Stack

### Jaeger
- Distributed tracing
- URL: http://localhost:16686
- Собирает traces через OTLP

### Prometheus
- Метрики приложения
- URL: http://localhost:9090
- Scrape interval: 15s

### Grafana
- Дашборды
- URL: http://localhost:3001
- Интеграция с Prometheus и Jaeger

### Portainer
- Docker management UI
- URL: http://localhost:9000

## 🐳 Infrastructure

### Docker
- Контейнеризация всех сервисов
- Multi-stage builds для Go

### Docker Compose
- Оркестрация локально
- Файл: `go-deployment/docker-compose.yml`

**Сервисы:**
- `postgres` - PostgreSQL 15
- `redis` - Redis 7
- `control-plane` - Control Plane (Go)
- `agent` - Infrastructure Agent (Go)
- `jaeger` - Jaeger all-in-one
- `prometheus` - Prometheus
- `grafana` - Grafana
- `portainer` - Portainer

## 🔧 Development Tools

### VSCode
- Go extension
- Docker extension

### Git
- Version control
- Conventional commits

## 🌐 API

### REST API
- Base URL: http://localhost:8444
- Content-Type: application/json
- Authentication: Cookie-based sessions (Web UI)
- Authorization: Bearer token (Agents)

### WebSocket (planned)
- Real-time updates
- Agent communication

## 📁 Configuration Files

**Control Plane:**
- `go-deployment/docker-compose.yml` - Docker setup
- `go-deployment/configs/init-db.sql` - DB initialization
- `control-plane-go/go.mod` - Go dependencies

**Environment Variables:**
```bash
DATABASE_URL=postgres://aidevops:aidevops_pass_123@postgres:5432/aidevops
PORT=8444
SESSION_SECRET=change-me-in-production
JAEGER_ENDPOINT=http://jaeger:4318
```

## 🚀 Deployment

### Development
```powershell
cd d:/project/ai-devops/go-deployment
docker-compose up -d
```

### Production (planned)
- Kubernetes
- Helm charts
- High Availability
- SSL/TLS
