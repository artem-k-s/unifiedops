# System Patterns - Архитектура и Паттерны

## 🏗️ Архитектурные паттерны

### 1. Multi-Tenancy через tenant_id

**Принцип:** Каждая таблица содержит `tenant_id` для изоляции данных.

#### Схема БД
```sql
-- Все основные таблицы содержат tenant_id
CREATE TABLE agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    hostname VARCHAR(255) NOT NULL,
    -- ...
    CONSTRAINT fk_agents_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
);

CREATE INDEX idx_agents_tenant_id ON agents(tenant_id);
```

#### Примеры queries с фильтрацией

**Файл:** `control-plane-go/internal/database/agents.go`
```go
func (db *Database) ListAgents(ctx context.Context, tenantID string) ([]*Agent, error) {
    query := `
        SELECT id, tenant_id, hostname, status, last_heartbeat
        FROM agents
        WHERE tenant_id = $1
        ORDER BY created_at DESC
    `
    // ...
}
```

**Важно:** Никогда не делайте запросы без фильтрации по tenant_id!

### 2. RBAC (Role-Based Access Control)

#### Двухуровневая система ролей

**Уровень 1: Global Roles (users.role)**
- Хранится в таблице `users`, колонка `role`
- Значения: `admin`, `user`, `viewer`
- Контролирует системный доступ

**Уровень 2: Organization Roles (user_organizations.role)**
- Хранится в таблице `user_organizations`
- Значения: `org_admin`, `org_user`, `org_viewer`
- Контролирует доступ внутри организации

#### Схема связей
```
users (id, tenant_id, username, role)
  ↓ многие-ко-многим
user_organizations (user_id, organization_id, role)
  ↓
organizations (id, tenant_id, name)
```

#### Проверка прав доступа

**Файл:** `control-plane-go/internal/api/rest/handlers_commands.go`
```go
func (api *API) handleExecuteCommand(w http.ResponseWriter, r *http.Request) {
    user := auth.GetUserFromContext(r.Context())
    
    // 1. Global admin имеет полный доступ
    if user.Role == "admin" {
        // Разрешено
        return
    }
    
    // 2. Проверяем организационные роли
    userOrgs, err := api.db.GetUserOrganizations(r.Context(), user.ID)
    if err != nil {
        http.Error(w, "Forbidden", http.StatusForbidden)
        return
    }
    
    // 3. Собираем список организаций где user - org_admin
    var allowedOrgIDs []string
    for _, uo := range userOrgs {
        if uo.Role == "org_admin" {
            allowedOrgIDs = append(allowedOrgIDs, uo.OrganizationID)
        }
    }
    
    // 4. Проверяем доступ к целевому ресурсу
    if !contains(allowedOrgIDs, resourceOrgID) {
        http.Error(w, "Forbidden: no access to this organization", http.StatusForbidden)
        return

### 3. Organization Isolation

#### Привязка ресурсов к организациям

**Агенты привязаны к организациям:**
```sql
CREATE TABLE agents (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    organization_id UUID REFERENCES organizations(id),
    -- ...
);
```

**API Keys привязаны к организациям:**
```sql
CREATE TABLE api_keys (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    organization_id UUID REFERENCES organizations(id),
    -- ...
);
```

#### Фильтрация по организациям

**Файл:** `control-plane-go/internal/api/rest/rest.go`
```go
func (api *API) handleListAgents(w http.ResponseWriter, r *http.Request) {
    user := auth.GetUserFromContext(r.Context())
    
    var agents []*database.Agent
    
    if user.Role == "admin" {
        // Global admin видит всех агентов
        agents, _ = api.db.ListAgents(r.Context(), user.TenantID)
    } else {
        // Обычные пользователи видят только агентов своих организаций
        userOrgs, _ := api.db.GetUserOrganizations(r.Context(), user.ID)
        
        var orgIDs []string
        for _, uo := range userOrgs {
            orgIDs = append(orgIDs, uo.OrganizationID)
        }
        
        agents, _ = api.db.ListAgentsByOrganizations(r.Context(), user.TenantID, orgIDs)
    }
    
    api.respondJSON(w, agents)
}
```

## 📁 Структура кода

### Control Plane структура
```
control-plane-go/
├── cmd/
│   └── control-plane/
│       └── main.go                 # Entrypoint, setup
│
├── internal/
│   ├── api/rest/
│   │   ├── rest.go                 # API setup, routes
│   │   ├── handlers_web.go         # Web UI handlers
│   │   ├── handlers_agents.go      # Agent management API
│   │   ├── handlers_commands.go    # Command execution
│   │   ├── handlers_services.go    # Service management
│   │   ├── handlers_users.go       # User CRUD
│   │   ├── handlers_organizations.go  # Organization management
│   │   ├── handlers_user_organizations.go  # User-Org relations
│   │   ├── handlers_settings_page.go  # Settings page logic
│   │   └── handlers_apikeys.go     # API Keys management
│   │
│   ├── auth/
│   │   ├── auth.go                 # Auth service
│   │   ├── middleware.go           # Auth middleware, RBAC checks
│   │   ├── session.go              # Session management
│   │   └── roles.go                # Role definitions
│   │
│   ├── database/
│   │   ├── database.go             # DB connection pool
│   │   ├── users.go                # User queries
│   │   ├── agents.go               # Agent queries
│   │   ├── organizations.go        # Organization queries
│   │   ├── api_keys.go             # API Keys queries
│   │   ├── commands.go             # Command queries
│   │   └── models.go               # Data models
│   │
│   └── services/
│       └── (planned)
│
├── templates/
│   ├── layout/
│   │   └── base.html               # Base template
│   ├── pages/
│   │   ├── dashboard.html          # Main dashboard
│   │   ├── login.html              # Login page
│   │   └── settings_new.html       # Settings page
│   └── partials/
│       ├── settings_users.html     # User management partial
│       ├── settings_organizations.html  # Org management partial
│       ├── settings_apikeys.html   # API Keys partial
│       └── user_modals.html        # User create/edit modals
│

## 🗄️ Database Schema

**Файл:** `go-deployment/configs/init-db.sql`

**Ключевые таблицы:**
- `tenants` - изоляция на уровне тенантов
- `users` - пользователи с global roles
- `organizations` - организации внутри тенантов
- `user_organizations` - связь users ↔ organizations + org roles
- `agents` - серверные агенты (привязаны к org)
- `api_keys` - ключи аутентификации (привязаны к org)
- `sessions` - веб-сессии
- `audit_log` - аудит действий

## 📐 Coding Patterns

### Database Queries
```go
// Всегда фильтруем по tenant_id
func (db *Database) ListAgents(ctx context.Context, tenantID string) ([]*Agent, error) {
    query := `SELECT * FROM agents WHERE tenant_id = $1`
}
```

### Handler Pattern
```go
func (api *API) handleSomeAction(w http.ResponseWriter, r *http.Request) {
    user := auth.GetUserFromContext(r.Context())
    // 1. Проверка auth
    // 2. Проверка RBAC
    // 3. Фильтрация по tenant_id
    // 4. Бизнес-логика
    // 5. Ответ
}
```

### Middleware
```go
// AuthMiddleware проверяет сессию
r.Use(api.authService.AuthMiddleware)

// RequireRole проверяет роль
r.Use(api.authService.RequireRole("admin", "org_admin"))
```

## 🎯 Добавление нового ресурса

1. Создать таблицу с `tenant_id` и `organization_id`
2. Добавить model в `internal/database/models.go`
3. Создать queries в `internal/database/<resource>.go`
4. Создать handlers в `internal/api/rest/handlers_<resource>.go`
5. Добавить RBAC проверки
6. Добавить routes в `rest.go`
7. Обновить UI templates


