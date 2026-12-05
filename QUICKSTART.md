# 🚀 Быстрый старт AI-DevOps Platform

## Предварительные требования

- Docker Desktop (Windows) или Docker + Docker Compose (Linux/Mac)
- Go 1.21+ (для сборки агента)
- Git

## Шаг 1: Клонируйте репозиторий

```bash
git clone <repository-url>
cd ai-devops
```

## Шаг 2: Запустите инфраструктуру

Перед запуском задайте пароли PostgreSQL и Grafana в окружении Docker Compose. [Настройка паролей](go-deployment/README.md#1-build-and-start)

```bash
cd go-deployment
docker-compose up -d
```

**Что запустится:**
- PostgreSQL (база данных)
- Redis (кеш)
- Control Plane (веб-интерфейс + gRPC API)
- Prometheus (метрики)
- Grafana (визуализация)
- OTEL Collector (сбор метрик)
- Jaeger (трассировка)

**Проверьте статус:**
```bash
docker-compose ps
```

Все контейнеры должны быть в статусе `Up` или `Healthy`.

## Шаг 3: Откройте Web UI

Откройте в браузере: http://localhost:8444

Вы увидите Dashboard с пустым списком агентов.

## Шаг 4: Соберите и запустите агента

### Windows:
```bash
cd ../infra-agent-go
go build -o bin/infra-agent.exe cmd/agent/main.go
.\bin\infra-agent.exe --grpc localhost:9444 --otlp localhost:4317
```

### Linux/Mac:
```bash
cd ../infra-agent-go
go build -o bin/infra-agent cmd/agent/main.go
./bin/infra-agent --grpc localhost:9444 --otlp localhost:4317
```

**Вы увидите в консоли:**
```
2024/11/11 17:00:00 Starting agent...
2024/11/11 17:00:00 Registering with control plane...
2024/11/11 17:00:01 Successfully registered! Agent ID: xxx-xxx-xxx
2024/11/11 17:00:01 Starting heartbeat (every 30s)
2024/11/11 17:00:01 Starting metrics collection (every 10s)
```

## Шаг 5: Проверьте агента в Web UI

1. Обновите страницу Dashboard: http://localhost:8444
2. Вы увидите зарегистрированного агента со статусом **active**
3. Кликните на агента → откроется Agent Detail
4. В Activity Log увидите события:
   - ✅ Agent Registered
   - ✅ Agent Approved

## Шаг 6: Проверьте метрики

### Prometheus UI
Откройте: http://localhost:9090

Введите query:
```promql
aidevops_system_cpu_usage_percent
```

Вы увидите метрики CPU от вашего агента.

### Grafana
Откройте: http://localhost:3000

- Username: `admin`
- Password: `admin`

**Настройте Prometheus datasource:**
1. Configuration → Data Sources → Add data source
2. Выберите Prometheus
3. URL: `http://prometheus:9090`
4. Save & Test

**Создайте dashboard:**
1. Create → Dashboard → Add new panel
2. Query: `aidevops_system_cpu_usage_percent`
3. Save

## Шаг 7: Протестируйте reconnection

1. Остановите агента (Ctrl+C)
2. Подождите **2+ минуты**
3. Обновите Dashboard → статус агента изменится на **inactive**
4. Запустите агента снова
5. Откройте Agent Detail → в Activity Log появится событие:
   - ✅ Agent Reconnected

## 🎯 Готово!

Теперь у вас работает:
- ✅ Control Plane с веб-интерфейсом
- ✅ Агент с автоматической регистрацией
- ✅ Activity Log событий
- ✅ OpenTelemetry метрики в Prometheus
- ✅ Real-time мониторинг статусов

## 📊 Доступные сервисы

| Сервис | URL | Credentials |
|--------|-----|-------------|
| Dashboard | http://localhost:8444 | - |
| Prometheus | http://localhost:9090 | - |
| Grafana | http://localhost:3000 | admin/admin |
| Jaeger | http://localhost:16686 | - |

## 🔍 Troubleshooting

### Агент не подключается
```bash
# Проверьте что Control Plane запущен
docker-compose ps control-plane

# Проверьте логи
docker-compose logs control-plane
```

### Нет метрик в Prometheus
```bash
# Проверьте OTEL Collector
docker-compose logs otel-collector

# Проверьте что агент отправляет метрики
# В логах агента должно быть: "Sending metrics..."
```

### База данных не доступна
```bash
# Проверьте PostgreSQL
docker-compose ps postgres

# Пересоздайте базу
docker-compose down -v
docker-compose up -d
```

## 📚 Дальнейшие шаги

1. Настройте Grafana dashboards для визуализации метрик
2. Добавьте алерты в Prometheus
3. Запустите несколько агентов на разных машинах
4. Изучите API: http://localhost:8444/api/v1/agents

## 🤝 Нужна помощь?

Создайте issue в GitHub репозитории.
