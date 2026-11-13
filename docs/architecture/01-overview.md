# Архитектурный обзор AI-DevOps Platform

## Введение

AI-DevOps Platform — это open-source платформа для управления ИТ-инфраструктурой, которая объединяет традиционные инструменты DevOps/SRE с возможностями искусственного интеллекта для автоматического анализа и исправления проблем.

## Цели и задачи

### Основная цель

Создать единую платформу, которая **не просто мониторит инфраструктуру, а активно участвует в её поддержке** через цикл:

> **Observe → Understand → Decide → Act → Verify**

### Ключевые задачи

1. **Inventory Management** — автоматический сбор и актуализация данных об инфраструктуре
2. **Observability** — сбор метрик, логов и трейсов
3. **Configuration Management** — управление конфигурацией хостов
4. **Remote Execution** — выполнение команд и задач на удаленных хостах
5. **AI Investigation** — интеллектуальный анализ проблем с помощью LLM
6. **Automated Remediation** — автоматическое исправление типовых проблем
7. **Audit & Compliance** — аудит всех операций и проверка соответствия политикам
8. **Multi-tenancy** — поддержка нескольких организаций/команд

## Принципы проектирования

### 1. Не изобретать велосипед

Максимально использовать существующие зрелые open-source проекты:
- SaltStack для remote execution
- GLPI для CMDB/inventory
- OpenTelemetry для observability
- Prometheus/Loki для хранения метрик/логов

**Наша зона ответственности**: оркестрация, интеграция, AI-анализ, автоматизация.

### 2. Четкое разделение ответственности

Каждый компонент делает свою работу:
- **Control Plane** — управление, оркестрация, API
- **Infra Agent** — node controller, не универсальный исполнитель
- **Специализированные агенты** — Salt Minion, OTel Collector, GLPI Agent

### 3. API-first подход

Все функции доступны через REST API и/или gRPC. UI — это просто клиент API.

### 4. Безопасность по умолчанию

- mTLS для всех коммуникаций
- Approval workflows для критичных операций
- Полный audit trail
- Multi-tenancy isolation

## High-Level архитектура

```text
┌──────────────────────────────────────────────────────────────┐
│                        AI/SRE PLATFORM                        │
├──────────────────────────────────────────────────────────────┤
│                                                               │
│  ┌────────────────┐            ┌──────────────────┐         │
│  │  CONTROL PLANE │            │    AI PLANE      │         │
│  │                │            │                  │         │
│  │  - REST API    │            │  - HolmesGPT     │         │
│  │  - gRPC Server │            │  - Ollama        │         │
│  │  - Job Queue   │            │  - Investigation │         │
│  │  - PostgreSQL  │            │  - Remediation   │         │
│  │  - Redis       │            │    Suggestions   │         │
│  │  - Policy Eng. │            │                  │         │
│  └────────┬───────┘            └──────────┬───────┘         │
│           │                                │                 │
└───────────┼────────────────────────────────┼─────────────────┘
            │                                │
            │      Integration Layer         │
            │                                │
     ┌──────┴──────┬──────────┬──────────┬──┴─────┐
     │             │          │          │        │
     v             v          v          v        v
  ┌─────┐      ┌─────┐   ┌──────┐   ┌──────┐ ┌──────┐
  │GLPI │      │Salt │   │ OTel │   │Prom. │ │ Loki │
  │CMDB │      │Exec.│   │Coll. │   │Metr. │ │ Logs │
  └──┬──┘      └──┬──┘   └───┬──┘   └───┬──┘ └───┬──┘
     │            │           │          │        │
     └────────────┴───────────┴──────────┴────────┘
                             │
                    ┌────────┴────────┐
                    │   INFRA AGENT   │
                    │  (Node Ctrl.)   │
                    └────────┬────────┘
                             │
              ┌──────────────┼──────────────┐
              │              │              │
              v              v              v
         ┌────────┐     ┌────────┐    ┌─────────┐
         │  Salt  │     │  OTel  │    │  GLPI   │
         │ Minion │     │ Agent  │    │  Agent  │
         └────────┘     └────────┘    └─────────┘
              │              │              │
         ┌────┴──────────────┴──────────────┴────┐
         │           HOST (Linux/Windows)        │
         └──────────────────────────────────────┘
```

## Ключевые потоки данных

### 1. Agent Registration & Heartbeat
```
Host → Infra Agent → Control Plane → Certificate Authority
                   ↓
            mTLS Connection established
                   ↓
            Periodic Heartbeat
```

### 2. Inventory Collection
```
Host → Infra Agent → Collect HW/OS/SW info
                   → Send to Control Plane
                   → Control Plane → GLPI CMDB
```

### 3. Observability
```
Host → OTel Agent → OTel Collector → Prometheus (metrics)
                                   → Loki (logs)
```

### 4. Job Execution
```
User/System → Control Plane API → Job Queue (Redis)
                                → Distribute to Agents
                                → Infra Agent → Salt Minion
                                → Execute Command
                                → Report Result
```

### 5. AI Investigation & Remediation
```
Alert → Control Plane → Collect Context (metrics, logs, inventory)
                     → HolmesGPT/Ollama → Analyze
                     → Generate Remediation Plan
                     → (if approved) Execute via Salt
                     → Verify Result
                     → Close Alert
```

