# AI-DevOps Platform

Open Source AI/SRE платформа для управления ИТ-инфраструктурой и автоматизации работы системных администраторов / DevOps / SRE.

## 🎯 Цель проекта

Создать полностью open-source платформу, которая объединяет:

- **Inventory / CMDB** - учет инфраструктуры
- **Observability** - мониторинг и наблюдаемость
- **Configuration Management** - управление конфигурацией
- **Remote Host Management** - удаленное управление хостами
- **AI Investigation** - AI-анализ проблем
- **Automated Remediation** - автоматическое исправление
- **Audit & Policy** - аудит и политики
- **Multi-tenancy** - мультиарендность

## 🔄 Основная идея

> **Observe → Understand → Decide → Act → Verify**

Система не просто показывает проблему, а:
1. Обнаруживает проблему
2. Собирает контекст
3. Понимает причину (AI)
4. Предлагает решение
5. Выполняет исправление (при разрешении)
6. Проверяет результат
7. Фиксирует результат

## 🏗️ Архитектура

Платформа построена на интеграции зрелых open-source компонентов.

Полная архитектурная документация доступна в [docs/architecture/](docs/architecture/).

## 🧩 Ключевые компоненты

| Компонент | Решение | Назначение |
|-----------|---------|------------|
| Control Plane | Собственная разработка (Go) | Оркестрация, API, управление |
| Infra Agent | Собственная разработка (Go) | Node controller |
| Host Management | SaltStack | Выполнение команд и конфигурация |
| CMDB/Inventory | GLPI | Учет инфраструктуры |
| Telemetry | OpenTelemetry | Сбор метрик и логов |
| AI Investigation | HolmesGPT | Анализ проблем |
| Local LLM | Ollama | Локальная AI модель |
| Metrics | Prometheus/VictoriaMetrics | Хранение метрик |
| Logs | Loki | Хранение логов |
| Database | PostgreSQL | Основная БД |
| Cache/Queue | Redis | Кеш и очереди |

## 📚 Документация

Детальная документация доступна в директории `docs/`:

### Архитектура
- [Общий обзор](docs/architecture/01-overview.md)
- [Компоненты системы](docs/architecture/02-components.md)
- [Потоки данных](docs/architecture/03-data-flow.md)
- [Безопасность](docs/architecture/04-security.md)

### API
- [REST API Control Plane](docs/api/control-plane-rest-api.md)
- [Protocol Buffers](docs/protocols/agent.proto)

### База данных
- [Схема БД](docs/database/schema.md)

### Агент
- [Конфигурация](docs/agent/configuration.md)

## 🚀 Быстрый старт

### Требования

**Control Plane**:
- Go 1.21+
- Docker + Docker Compose
- PostgreSQL 15+ (в Docker)
- Redis 7+ (в Docker)

**Infra Agent**:
- Windows/Linux/macOS
- Go 1.21+ (для сборки)

### Запуск

1. **Запустите инфраструктуру**:
```bash
cd go-deployment
docker-compose up -d
```

2. **Соберите агента**:
```bash
cd infra-agent-go
go build -o bin/infra-agent.exe cmd/agent/main.go
```

3. **Запустите агента**:
```bash
.\bin\infra-agent.exe --grpc localhost:9444 --otlp localhost:4317
```

4. **Откройте Web UI**:
- Dashboard: http://localhost:8444
- Prometheus: http://localhost:9090
- Grafana: http://localhost:3000 (admin/admin)
- Jaeger: http://localhost:16686

### Доступные сервисы

| Сервис | URL | Описание |
|--------|-----|----------|
| Control Plane Web | http://localhost:8444 | Веб-интерфейс управления |
| Control Plane gRPC | localhost:9444 | gRPC API для агентов |
| Prometheus | http://localhost:9090 | Метрики |
| Grafana | http://localhost:3000 | Визуализация |
| Jaeger | http://localhost:16686 | Трассировка |
| OTEL Collector | localhost:4317 | OTLP endpoint |

## 🗺️ Roadmap

### Phase 1: Foundation ✅ ЗАВЕРШЕНО
- [x] Архитектурная документация
- [x] API спецификации
- [x] Protocol Buffers определения
- [x] Database schema
- [x] Development Lab (Docker Compose)

### Phase 2: Core MVP ✅ ЗАВЕРШЕНО
- [x] Control Plane: Agent Registration
- [x] Infra Agent: Identity & Registration
- [x] Agent-Control Plane communication (gRPC)
- [x] Web UI Dashboard
- [x] Agent Detail с Activity Log
- [x] OpenTelemetry метрики
- [x] Prometheus + Grafana integration
- [x] Activity Log для событий агентов

### Phase 3: Inventory & Integrations
- [ ] GLPI integration
- [ ] OpenTelemetry integration
- [ ] Salt integration

### Phase 4: Job Execution
- [ ] Job queue
- [ ] Job distribution
- [ ] Result collection

### Phase 5: AI & Remediation
- [ ] HolmesGPT integration
- [ ] Automated remediation

## 🤝 Contributing

Мы приветствуем контрибьюции!

## 📄 Лицензия

Apache License 2.0 - см. файл [LICENSE](LICENSE)

---

**Статус проекта**: ✅ Phase 2 завершена - работающий MVP с мониторингом и Activity Log

## 🎉 Реализованные возможности

### ✅ Agent Management
- Автоматическая регистрация агентов через gRPC
- Heartbeat каждые 30 секунд
- Определение статуса: active (< 2 мин), inactive (> 2 мин), pending
- Agent Detail страница с системной информацией

### ✅ Activity Log
- Отслеживание событий: registered, approved, reconnected
- Хранение в PostgreSQL (таблица `agent_activity_log`)
- API endpoint: `GET /api/v1/agents/{id}/activity`
- Real-time обновление каждые 10 секунд

### ✅ OpenTelemetry Metrics
- Сбор метрик: CPU, Memory, Disk, Network
- Agent → OTLP (4317) → OTEL Collector → Prometheus (8889)
- Метрики с префиксом `aidevops_system_*`
- Готово для Grafana dashboards

### ✅ Web UI
- Dashboard с общей статистикой
- Список агентов с real-time статусами
- Agent Detail с Activity Log
- Responsive дизайн (Bootstrap 5 + Alpine.js)
