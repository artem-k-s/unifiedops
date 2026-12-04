# Testing Guide

## 📋 Структура тестов

```
control-plane-go/
├── internal/
│   ├── database/
│   │   ├── test_helpers.go           # Helper функции для тестов
│   │   ├── users_test.go             # Unit tests для users
│   │   └── organizations_test.go     # Unit tests для organizations
│   └── auth/
│       └── (будущие тесты)
└── tests/
    ├── integration/                  # Integration tests (TODO)
    └── e2e/                          # End-to-End tests (TODO)
```

## 🚀 Запуск тестов

### Быстрые тесты (без БД)
```bash
cd control-plane-go
make test-short
```

### Unit тесты (с БД)
```bash
# Запустить БД
cd ../go-deployment
docker-compose up -d postgres

# Запустить тесты
cd ../control-plane-go
make test-unit
```

### Все тесты
```bash
make test
```

### Coverage report
```bash
make test-coverage
# Откроется coverage.html в браузере
```

## 📝 Написанные тесты

### database/users_test.go
- ✅ `TestGetUserByUsername` - получение пользователя по username
- ✅ `TestGetUserByEmail` - проверка email uniqueness
- ✅ `TestMultiTenancyIsolation` - изоляция пользователей по tenant_id

### database/organizations_test.go
- ✅ `TestListUsersByOrganizations` - фильтрация пользователей по организациям (для org_admin)
- ✅ `TestGetUserOrganizations` - получение организаций пользователя

## 🧪 Что проверяют тесты

### Multi-tenancy
- ✅ Пользователи изолированы по tenant_id
- ✅ Tenant A не видит данные Tenant B
- ✅ Все запросы фильтруются по tenant_id

### RBAC
- ✅ Org Admin видит только пользователей из своих организаций
- ✅ Фильтрация по organization_id работает корректно

### Data Integrity
- ✅ Email uniqueness
- ✅ Foreign key constraints
- ✅ User/Organization relationships

## 🔧 Переменные окружения

Сценарии с PostgreSQL используют `TEST_DATABASE_URL` и пропускаются, если переменная не задана. Указывайте отдельную тестовую БД, поскольку проверки очищают таблицы. Скрипт для Windows создаёт эту БД автоматически. [Руководство для Windows](../docs/development/TESTING_WINDOWS_JS.md)

## 📊 Текущее покрытие

Запустите `make test-coverage` для актуального отчёта.

## 🎯 Roadmap

### Week 2: Integration Tests ✅ COMPLETED
- ✅ `tests/integration/setup_test.go` - test environment & helpers
- ✅ `tests/integration/rbac_test.go` - RBAC scenarios (4 tests)
- ✅ `tests/integration/multitenancy_test.go` - Tenant isolation (4 tests)

**Integration Tests (8 tests):**
- `TestRBAC_OrgAdminCanOnlySeeOwnOrganizations`
- `TestRBAC_GlobalAdminSeesAllOrganizations`
- `TestRBAC_OrgAdminCannotAccessOtherOrgs`
- `TestRBAC_OrgUserCannotManageUsers`
- `TestMultiTenancy_UsersIsolation`
- `TestMultiTenancy_OrganizationsIsolation`
- `TestMultiTenancy_AgentsIsolation`
- `TestMultiTenancy_CrossTenantDataLeak`

### Week 3: E2E Tests
- [ ] `tests/e2e/agent_lifecycle_test.go` - Full agent flow
- [ ] `tests/e2e/user_management_test.go` - User CRUD workflow

### Week 4: CI/CD
- [ ] GitHub Actions workflow
- [ ] Automated test runs on PR
- [ ] Coverage tracking

## 💡 Tips

1. **Пропуск DB тестов**: используйте `-short` флаг
   ```bash
   go test -short ./...
   ```

2. **Запуск одного теста**:
   ```bash
   go test -v -run TestGetUserByUsername ./internal/database/
   ```

3. **Verbose output**:
   ```bash
   go test -v ./internal/database/
   ```

4. **Очистка test data**: тесты автоматически очищают данные после выполнения
