# UnifiedOps

**On-Premise Infrastructure Operations & Security Platform for SMB**

[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.26%2B-blue.svg)](https://go.dev/)
[![Phase](https://img.shields.io/badge/phase-0%20complete-green.svg)](docs/PHASE0_COMPLETE.md)

UnifiedOps — платформа для управления on-premise инфраструктурой малого и среднего бизнеса с фокусом на безопасность, простоту развёртывания и единый UX.

> ⚠️ **Status:** Active development. Phase 0 (Security Baseline) complete. Not production-ready without additional hardening.

---

## 🎯 Возможности

### Реализовано (Phase 0)
- ✅ Multi-tenant Control Plane (Go REST API + gRPC)
- ✅ Cross-platform Agent (Windows/Linux with mTLS)
- ✅ Secure Communication (TLS 1.3 + client certificates)
- ✅ Asset Discovery (systems and services)
- ✅ RBAC (role-based access control)
- ✅ Observability (OpenTelemetry, Prometheus, Grafana, Jaeger)
- ✅ Security Baseline (command execution blocked, API key required)

### В разработке (Phase 1+)
- 🔄 Typed operations (безопасная замена arbitrary shell execution)
- 🔄 Service management
- 🔄 Интеграция с OpenBao, Trivy, Wazuh
- 🔄 AI-powered assistance

---

## 🚀 Quick Start

### Prerequisites
- Docker & Docker Compose
- Go 1.26.0+ по `go.mod` (для Windows проверен Go 1.27)

### 1. Клонировать и настроить

```bash
git clone https://github.com/artem-k-s/unifiedops.git
cd unifiedops
```

### 2. Генерация TLS сертификатов

```bash
bash pki/generate-certs.sh
```

### 3. Запуск Control Plane

Задайте пароли PostgreSQL и Grafana в окружении Docker Compose. [Переменные и обновление существующей установки](go-deployment/README.md#1-build-and-start)

```bash
docker compose -f go-deployment/docker-compose.yml up -d --build
```

Перед первым входом создайте администратора командой `bootstrap-admin`. Затем откройте `https://localhost:8444` с доверенным сертификатом CA стенда. [Первичная настройка администратора](go-deployment/README.md#creating-the-first-administrator)

### 4. Запуск Agent (опционально)

Выпустите ключ организации в настройках Control Plane. Для каждого агента используйте свой клиентский сертификат. [Настройка агента](docs/agent/configuration.md#grpc-registration-and-heartbeat)

```bash
cd infra-agent-go
export AGENT_API_KEY="your-key-from-control-plane"
export ENABLE_MTLS="true"
export CERT_FILE="../pki/clients/agent.pem"
export KEY_FILE="../pki/clients/agent-key.pem"
export CA_FILE="../pki/ca/ca.pem"
go run ./cmd/agent -grpc localhost:9444 -otlp localhost:4317
```

Подробнее: [Agent Testing Guide](docs/AGENT_TESTING_GUIDE.md)

---

## 📚 Документация

### Общая
- [Текущий этап и карта возможностей](docs/FEATURES.md) — статус каждой функции и номера для выбора приоритетов
- [Project Brief](memory-bank/projectbrief.md) — видение проекта
- [Product Context](memory-bank/productContext.md) — целевая аудитория
- [Tech Context](memory-bank/techContext.md) — технический стек
- [Roadmap](memory-bank/ROADMAP.md) — план развития

### Security
- [Phase 0 Complete](docs/PHASE0_COMPLETE.md) — достигнутые результаты
- [Security Audit](docs/SECURITY_AUDIT_PHASE0.md) — audit report
- [Security Blockers](docs/SECURITY_BLOCKERS.md) — почему features заблокированы
- [Secret Rotation](docs/SECRET_ROTATION_GUIDE.md) — процедуры ротации

### Development
- [Запуск JavaScript-тестов в Windows 11](docs/development/TESTING_WINDOWS_JS.md)
- [План покрытия и правила написания тестов](docs/development/TEST_PLAN.md)
- [Implementation Baseline](docs/architecture/IMPLEMENTATION_BASELINE.md)
- [System Patterns](memory-bank/systemPatterns.md)
- [ADR Index](memory-bank/decisions/)

---

## 🔒 Безопасность

### Phase 0 — Security Baseline ✅

**Критические fixes:**
- ❌ Arbitrary command execution → ✅ BLOCKED
- ❌ Default API key → ✅ REMOVED (requires explicit config)
- ✅ mTLS working (TLS 1.3 + client certificates)
- ✅ Command processor disabled until typed operations ready
- ✅ Agent registration with proper organization binding

**Verification:**
- Windows Agent: ✅ Tested
- Linux Agent: ✅ Tested
- Command blocking: ✅ Verified via UI

**Security audit:** [docs/SECURITY_AUDIT_PHASE0.md](docs/SECURITY_AUDIT_PHASE0.md)

### Reporting Security Issues

**НЕ создавайте публичные GitHub issues для security vulnerabilities.**

---

## 🛠️ Development

```bash
# Build
cd control-plane-go && go build -o bin/control-plane ./cmd/server
cd infra-agent-go && go build -o bin/infra-agent cmd/agent/main.go

# Tests
go test ./...

# Coverage
go test -coverprofile=coverage.out ./...
```

---

## 🤝 Contributing

1. Прочитайте [.clinerules](.clinerules) — правила разработки
2. Следуйте [System Patterns](memory-bank/systemPatterns.md)
3. Добавляйте тесты для новой функциональности
4. Обновляйте Memory Bank после значимых изменений

---

## 📄 License

Apache License 2.0 — см. [LICENSE](LICENSE)

---

## 📊 Project Status

**Phase:** Phase 0 ✅ → Phase 1 (starting)  
**Security:** Baseline established  
**Docs:** 50+ documentation files  
**Target:** Production-ready Q1 2027

---

**⭐ Star this repo if you find it useful!**

