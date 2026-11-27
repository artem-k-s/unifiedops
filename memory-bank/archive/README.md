# Memory Bank — UnifiedOps

## Назначение
Memory Bank хранит устойчивый контекст для разработчика и AI coding assistants. Он не заменяет код, тесты, миграции, API-контракты и конфигурацию.

## Читать перед задачей
1. `activeContext.md`
2. `projectbrief.md`
3. `productContext.md`
4. `techContext.md`
5. `systemPatterns.md`
6. `SECURITY.md`
7. `progress.md`
8. `ROADMAP.md`
9. относящиеся ADR в `decisions/`

## Обновление
- `activeContext.md` — текущая задача и состояние.
- `progress.md` — после завершения функциональной задачи.
- `systemPatterns.md` — при изменении архитектурных правил.
- Новое долговременное решение — отдельный ADR.
- `techContext.md` — только подтверждённые технологии и пути.
- Не сохранять секреты, реальные IP/hostname клиентов, токены и персональные данные.

## Статусы
- `IMPLEMENTED` — подтверждено кодом и тестом.
- `PARTIAL` — реализована часть сценария.
- `PLANNED` — согласовано, но не реализовано.
- `UNKNOWN` — не подтверждено.
- `BLOCKED` — нельзя безопасно продолжать до устранения блокера.

## Приоритет источников
Код/миграции/тесты → ADR → activeContext/progress → остальные документы → старые README.
