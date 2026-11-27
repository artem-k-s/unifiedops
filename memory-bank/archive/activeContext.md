# Active Context - Текущая работа

## 🎯 Текущая задача

### ✅ Users API с Multi-tenancy и RBAC - ЗАВЕРШЕНО (2026-11-13)

**Статус:** ✅ Все тесты проходят (8/8 PASS - 100%)

## 📝 Недавние изменения (2026-11-13)

### 1. Users API с Multi-tenancy

**Database Layer:**
- ✅ `ListUsersByTenant()` - фильтрация по tenant_id
- ✅ `GetUserByIDByTenant()` - проверка принадлежности к тенанту
- ✅ Защита от cross-tenant data leak

**REST API:**
- ✅ `GET /api/v1/users` - список с RBAC (admin видит всех, org_admin только своих)
- ✅ `GET /api/v1/users/{id}` - получение с проверкой tenant

**UI Endpoint:**
- ✅ `GET /settings/users` - доступ только admin и org_admin (403 для org_user)

**Integration Tests: 8/8 PASS**
```
Multi-tenancy: 4/4 PASS
✅ TestMultiTenancy_UsersIsolation (0.24s)
✅ TestMultiTenancy_OrganizationsIsolation (0.14s)
✅ TestMultiTenancy_AgentsIsolation (0.15s)
✅ TestMultiTenancy_CrossTenantDataLeak (0.26s)

RBAC: 4/4 PASS
✅ TestRBAC_OrgAdminCanOnlySeeOwnOrganizations (0.20s)
✅ TestRBAC_GlobalAdminSeesAllOrganizations (0.26s)
✅ TestRBAC_OrgAdminCannotAccessOtherOrgs (0.19s)
✅ TestRBAC_OrgUserCannotManageUsers (0.14s)
```

**Git commits:**
```
78dd139 feat: добавлен RBAC для /settings/users endpoint
36dcd4f feat: добавлен Users API с полной поддержкой multi-tenancy и RBAC
248974c fix: устранены дубликаты методов в queries.go
```

## 🔑 ВАЖНОЕ ПРАВИЛО: Обязательное тестирование

### ⚠️ При добавлении ЛЮБОГО нового функционала ОБЯЗАТЕЛЬНО создавать тесты!

**Типы тестов:**
1. **Unit tests** - для database layer
2. **Integration tests** - для API endpoints и RBAC
3. **E2E tests** - для полных workflow (планируется)

**Процесс разработки:**
```
1. Реализовать функционал
2. Написать тесты (unit + integration)
3. Убедиться, что ВСЕ тесты проходят (100% PASS)
4. Зафиксировать в git
5. Обновить документацию
```

**Команды:**
```bash
make test-unit           # Unit тесты
make test-integration    # Integration тесты
make test-all           # Все тесты
make test-coverage      # Coverage report
```

## 📋 Следующие шаги

### 🔴 КРИТИЧЕСКИЙ ПРИОРИТЕТ: SECURITY (Phase 1)
**Статус:** 🔴 NOT STARTED  
**Срок:** 3 недели  
**См. детали:** memory-bank/ROADMAP.md

**Week 1: TLS/mTLS Infrastructure**
- [ ] Настроить CA (Certificate Authority)
- [ ] Генерация сертификатов для Control Plane
- [ ] Генерация клиентских сертификатов для агентов
- [ ] Реализовать mTLS handshake
- [ ] Миграция HTTP → HTTPS

**Week 2: Command Execution Security**
- [ ] Whitelist команд (CRITICAL!)
- [ ] Unprivileged user для агента
- [ ] SELinux/AppArmor profiles
- [ ] Audit log для всех команд
- [ ] Rate limiting

**Week 3: API Security**
- [ ] API Key auth для gRPC
- [ ] JWT tokens для Web API
- [ ] Input validation middleware
- [ ] Security audit

### 🟠 Phase 2: Architecture Refactoring (после security)
- 📋 Pluggable backends (VictoriaMetrics, Loki)
- 📋 Agent minimization (UNIX philosophy)
- 📋 One port API (убрать gRPC)

### 🟡 Phase 3+: Features (после architecture)
- 📋 i18n (EN + RU)
- 📋 E2E Tests
- 📋 CI/CD
- 📋 GLPI Integration

**См. полный roadmap:** memory-bank/ROADMAP.md (22 недели)

## 🔄 Git Status

**HEAD:** 78dd139 feat: добавлен RBAC для /settings/users endpoint

**Статистика:**
- Unit tests: 5/5 PASS
- Integration tests: 8/8 PASS
- Coverage: ~70%
- Total: 13 tests, 100% success rate
