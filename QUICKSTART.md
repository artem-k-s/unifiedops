# 🚀 Быстрый старт AI-DevOps Platform

## Предварительные требования

- Docker Desktop (Windows) или Docker + Docker Compose (Linux/Mac)
- Go 1.26.0 или новее для сборки агента
- Git

## Шаг 1: Клонируйте репозиторий

```bash
git clone <repository-url>
cd unifiedops
```

## Шаг 2: Запустите инфраструктуру

Перед запуском задайте пароли PostgreSQL и Grafana в окружении Docker Compose. [Настройка паролей](go-deployment/README.md#1-build-and-start)

Для новой установки подготовьте TLS и клиентский сертификат. На Linux или macOS из корня проекта запустите `bash pki/generate-certs.sh`. В Windows запустите `generate-certs.ps1` из каталога `pki` и вернитесь в корень проекта. [Настройка TLS](TLS_SETUP.md)


```bash
cd go-deployment
docker compose up -d --build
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

Создайте администратора командой `bootstrap-admin`. Откройте `https://localhost:8444` с доверенным CA установки и войдите под новой учётной записью. [Первичная настройка администратора](go-deployment/README.md#creating-the-first-administrator)

## Шаг 4: Соберите и запустите агента

Выпустите ключ нужной организации в настройках Control Plane. Для каждого агента подготовьте отдельный клиентский сертификат. [Настройка агента](docs/agent/configuration.md#grpc-registration-and-heartbeat)

### Windows

```powershell
cd ../infra-agent-go
$agentCredential = [PSCredential]::new('agent', (Read-Host 'Organization API key' -AsSecureString))
$env:AGENT_API_KEY = $agentCredential.GetNetworkCredential().Password
Remove-Variable agentCredential
go build -o bin/infra-agent.exe ./cmd/agent
.\bin\infra-agent.exe -grpc localhost:9444 -otlp localhost:4317 -enable-mtls -cert ../pki/clients/agent.pem -key ../pki/clients/agent-key.pem -ca ../pki/ca/ca.pem
```

### Linux и macOS

```bash
cd ../infra-agent-go
read -rs -p 'Organization API key: ' AGENT_API_KEY
printf '\n'
export AGENT_API_KEY
go build -o bin/infra-agent ./cmd/agent
./bin/infra-agent -grpc localhost:9444 -otlp localhost:4317 -enable-mtls \
  -cert ../pki/clients/agent.pem -key ../pki/clients/agent-key.pem -ca ../pki/ca/ca.pem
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

1. Откройте Agents на `https://localhost:8444`.
2. Откройте зарегистрированного агента со статусом **pending** и нажмите **Approve**.
3. Кликните на агента → откроется Agent Detail
4. В Activity Log увидите события:
   - ✅ Agent Registered
   - ✅ Agent Approved

## Шаг 6: Проверьте метрики

### Prometheus UI
Откройте: http://localhost:9091

Введите query:
```promql
aidevops_system_cpu_usage_percent
```

Вы увидите метрики CPU от вашего агента.

### Grafana
Откройте: http://localhost:3001

- Username: `admin`
- Первичный пароль из `UNIFIEDOPS_GRAFANA_PASSWORD`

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
| Dashboard | https://localhost:8444 | Учётная запись Control Plane |
| Prometheus | http://localhost:9091 | - |
| Grafana | http://localhost:3001 | `admin` и первичный пароль из окружения |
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

# Посмотрите причину ошибки запуска PostgreSQL
docker compose logs --tail 100 postgres
```

## 📚 Дальнейшие шаги

1. Настройте Grafana dashboards для визуализации метрик
2. Добавьте алерты в Prometheus
3. Запустите несколько агентов на разных машинах
4. Изучите API: https://localhost:8444/api/v1/agents

## 🤝 Нужна помощь?

Создайте issue в GitHub репозитории.
