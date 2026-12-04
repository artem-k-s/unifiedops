# Testing Guide - Руководство по тестированию

На Windows 11 начните с [запуска JavaScript-тестов в PowerShell](docs/development/TESTING_WINDOWS_JS.md). Актуальные границы покрытия и требования к отдельной БД описаны в [плане тестирования](docs/development/TEST_PLAN.md).

## ⚠️ ОБЯЗАТЕЛЬНОЕ ПРАВИЛО

**При добавлении любого нового функционала ОБЯЗАТЕЛЬНО создавать тесты!**

## 🧪 Типы тестов

### 1. Unit Tests
Для database layer и бизнес-логики
```bash
make test-unit
```

### 2. Integration Tests
Для API endpoints, RBAC и multi-tenancy
```bash
make test-integration
```

### 3. E2E Tests (планируется)
Для полных workflow

## 📋 Процесс разработки

```
1. Реализовать функционал
2. Написать тесты:
   ✅ Unit tests для database методов
   ✅ Integration tests для API endpoints
   ✅ Проверить все RBAC сценарии
3. Убедиться, что ВСЕ тесты проходят (100% PASS)
4. Зафиксировать в git
5. Обновить документацию
```

## 🚀 Команды

```bash
# Быстрые тесты (без БД)
make test-short

# Unit тесты с БД
make test-unit

# Integration тесты
make test-integration

# Все тесты
make test-all

# Coverage report
make test-coverage
```

## ✅ Что должны проверять тесты

### Multi-tenancy изоляция:
- Пользователь видит только данные своего tenant
- Cross-tenant доступ запрещён
- Фильтрация по tenant_id работает

### RBAC сценарии:
- Admin видит всё в своём tenant
- Org Admin видит только свои организации
- Org User имеет ограниченный доступ

### Защита от утечек:
- Cross-tenant data leak тесты
- Проверка доступа к чужим ресурсам

## 📊 Результаты прежнего прогона

```
✅ Unit tests: 5/5 PASS
✅ Integration tests: 8/8 PASS
✅ Total: 13 tests (100% success rate)
✅ Coverage: ~70% критических компонентов
```

## 📚 Документация

- `.clinerules` - правила проекта с разделом тестирования
- `control-plane-go/TESTING.md` - детальная документация по тестам
- `memory-bank/activeContext.md` - текущий статус разработки

## 🎯 Пример хорошей практики

**Users API Implementation:**
- 2 database методов с multi-tenancy ✅
- 2 REST API endpoints с RBAC ✅
- 1 UI endpoint с проверкой прав ✅
- 8 integration tests (100% PASS) ✅
- **Результат: ГОТОВО К PRODUCTION** 🚀
