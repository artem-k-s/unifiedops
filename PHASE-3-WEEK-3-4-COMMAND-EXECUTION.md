# Phase 3 Week 3-4: Command Execution - Implementation Plan

## ✅ Готово:
- Proto обновлен (ExecuteCommand RPC добавлен)
- docs/protocols/agent.proto содержит CommandRequest/CommandResponse

## 🚧 Упрощенный подход (без регенерации proto):

Вместо полноценного gRPC ExecuteCommand (требует protoc), сделаем через:
1. Control Plane хранит pending commands в БД
2. Agent получает команды через Heartbeat response
3. Agent выполняет и отправляет результат через API

### Альтернатива: Direct REST endpoint на агенте

**Проблема:** Агенты за NAT, нельзя подключиться напрямую

### ✅ Решение: Command queue через Heartbeat

```
Flow:
1. User: Web UI → POST /api/v1/agents/{id}/execute {"command": "ls -la"}
2. Control Plane: Save to pending_commands table
3. Agent: Heartbeat → Response contains pending commands
4. Agent: Execute command → Send result via POST /api/v1/commands/{id}/result
5. Control Plane: Update command status
6. Web UI: Poll for result
```

## 📋 Implementation:

### 1. Database (10 min)
```sql
CREATE TABLE agent_commands (
    id UUID PRIMARY KEY,
    agent_id UUID REFERENCES agents(id),
    command TEXT NOT NULL,
    status VARCHAR(20), -- pending, running, completed, failed
    exit_code INT,
    stdout TEXT,
    stderr TEXT,
    error TEXT,
    timeout_seconds INT DEFAULT 30,
    created_at TIMESTAMP,
    started_at TIMESTAMP,
    completed_at TIMESTAMP
);
```

### 2. Control Plane API (30 min)
- POST /api/v1/agents/{id}/execute - create command
- GET /api/v1/commands/{id} - get command status
- POST /api/v1/commands/{id}/result - agent reports result
- Heartbeat returns pending commands

### 3. Agent Executor (30 min)
- Check heartbeat response for pending commands
- Execute commands with timeout
- Report results back

### 4. Web UI (20 min)
- Command textarea + Execute button
- Poll for result every 2 seconds
- Display output

## 🎯 Для Phase 3 достаточно этого подхода

**Later:** Когда будет время на setup protoc, можно мигрировать на полноценный gRPC ExecuteCommand

---
**Status:** Ready to implement
**Estimated time:** 2 hours

---

## ✅ PROGRESS UPDATE

### Completed (Backend):

1. **✅ Database (10 min)**
   - Таблица `agent_commands` создана
   - Индексы добавлены
   - Миграция 004 применена

2. **✅ Database Layer (20 min)**
   - Тип `AgentCommand` добавлен
   - `CreateCommand()` - создание команды
   - `GetCommand()` - получение статуса
   - `GetPendingCommands()` - получение pending команд для агента
   - `UpdateCommandStatus()` - обновление статуса
   - `UpdateCommandResult()` - сохранение результата

3. **✅ REST API (20 min)**
   - POST `/api/v1/agents/{id}/execute` - создать команду
   - GET `/api/v1/commands/{commandId}` - получить статус
   - POST `/api/v1/commands/{commandId}/result` - отправить результат (для агента)
   - Activity log integration

4. **✅ Compilation**
   - Код успешно компилируется

### TODO:

5. **⏳ Agent Integration (40 min)**
   - Обновить Heartbeat response (добавить pending commands)
   - Создать executor в агенте
   - Отправка результатов обратно

6. **⏳ Web UI (30 min)**
   - Command execution widget
   - Polling для результата
   - Display output

7. **⏳ Testing**
   - Пересборка Docker
   - End-to-end test

---
**Next:** Обновить gRPC Heartbeat response для отправки pending commands агенту