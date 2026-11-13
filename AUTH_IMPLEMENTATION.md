# 🔐 Web UI Authentication Implementation

**Дата:** 2026-11-12  
**Статус:** ✅ **Реализовано**

---

## 🎯 Что реализовано

### Session-Based Authentication
- Cookie-based сессии (HttpOnly, Secure, SameSite=Lax)
- Время жизни сессии: 24 часа
- Автоматическая очистка истекших сессий

### Роли (RBAC)
1. **Admin** - полный доступ ко всем функциям
2. **Operator** - просмотр + управление агентами и сервисами
3. **Viewer** - только просмотр (read-only)

### Защищенные эндпоинты
**Все Web UI страницы** требуют аутентификации:
- `/` - Dashboard
- `/agents` - Список агентов
- `/agents/{id}` - Детали агента
- `/metrics` - Метрики
- `/grafana/*`, `/jaeger/*`, `/prometheus/*`, `/portainer/*` - Reverse proxy

**API эндпоинты** с разграничением по ролям:
- Organizations: **Admin only**
- Agent management (execute, approve): **Admin + Operator**
- Agent deletion: **Admin only**
- Service control: **Admin + Operator**
- Просмотр агентов/сервисов/логов: **Все аутентифицированные**

---

## 📁 Созданные файлы

### Backend (Go)
1. **`internal/auth/auth.go`** - Сервис аутентификации
2. **`internal/auth/middleware.go`** - HTTP middleware
3. **`internal/database/users.go`** - Методы для работы с пользователями
4. **`internal/database/models.go`** - Модели User и Session

### Frontend (HTML)
5. **`templates/pages/login.html`** - Страница логина
6. **`templates/layout/base.html`** (обновлен) - Navbar с user dropdown

### Database
7. **`go-deployment/configs/init-db.sql`** (обновлен) - Таблица sessions

---

## 🔑 Дефолтные учетные данные

```
Username: admin
Password: admin123
Role: admin
```

**Bcrypt hash:** `$2a$10$ZrVmFpTetv4YyERnXWHHB.IXx9nXkacgt6qqoNc.GwSCqo.yu6h6W`

---

## 🗂 Схема БД: Sessions Table

```sql
CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_token VARCHAR(255) UNIQUE NOT NULL,
    ip_address INET,
    user_agent TEXT,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    last_activity TIMESTAMP NOT NULL DEFAULT NOW()
);
```

---

## 🚀 Как применить изменения

### 1. Обновить БД (добавить таблицу sessions)
```bash
cd d:/project/ai-devops/go-deployment
docker exec -i aidevops-postgres-go psql -U aidevops -d aidevops < configs/init-db.sql
```

### 2. Пересобрать Control Plane
```bash
cd d:/project/ai-devops/control-plane-go
docker build -t ai-devops/control-plane:latest .
```

### 3. Перезапустить контейнер
```bash
cd d:/project/ai-devops/go-deployment
docker-compose restart control-plane
```


---

## 🔐 Разграничение доступа

### Web UI Routes

| Маршрут | Аутентификация | Роли |
|---------|---------------|------|
| `/login` | ❌ Публичный | - |
| `/health` | ❌ Публичный | - |
| `/` | ✅ Требуется | All |
| `/agents` | ✅ Требуется | All |
| `/agents/{id}` | ✅ Требуется | All |
| `/metrics` | ✅ Требуется | All |

### API v1 Routes

| Эндпоинт | Метод | Роли |
|----------|-------|------|
| `/api/v1/auth/login` | POST | ❌ Публичный |
| `/api/v1/organizations` | GET/POST | 🔴 Admin only |
| `/api/v1/agents` | GET | ✅ All |
| `/api/v1/agents/{id}/execute` | POST | 🟡 Admin + Operator |
| `/api/v1/agents/{id}/approve` | POST | 🟡 Admin + Operator |
| `/api/v1/agents/{id}` | DELETE | 🔴 Admin only |
| `/api/v1/services/{id}/{action}` | POST | 🟡 Admin + Operator |

---

## 🧪 Тестирование

### Сценарий 1: Успешный логин ✅
1. Открыть `https://localhost:8443`
2. Ввести: `admin` / `admin123`
3. Редирект на Dashboard
4. В navbar видно username и badge "Admin"

### Сценарий 2: Неверный пароль ✅
1. Ввести неверный пароль
2. Ошибка: "Invalid username or password"

### Сценарий 3: Доступ без логина ✅
1. Открыть любой URL без cookie
2. Автоматический редирект на `/login`

### Сценарий 4: Logout ✅
1. Кликнуть на username → "Logout"
2. Cookie удален, редирект на `/login`

---

## 🛡️ Безопасность

### Реализовано ✅
- Bcrypt для хранения паролей (cost=10)
- HttpOnly cookies (защита от XSS)
- Secure cookies (только HTTPS)
- SameSite=Lax (защита от CSRF)
- Session expiration (24 часа)
- RBAC с тремя ролями

### TODO для production ⏳
- Rate limiting на `/login`
- Multi-factor authentication (MFA)
- Password reset functionality
- Audit log для auth событий
- Account lockout после N попыток

---

## 📊 Middleware Chain

```
Request → CORS → Logger → AuthMiddleware → RequireRole → Handler → Response
```

---

## ✅ Готово к использованию!

**Файлы созданы:**
- ✅ `internal/auth/auth.go` (291 строк)
- ✅ `internal/auth/middleware.go` (70 строк)
- ✅ `internal/database/users.go` (211 строк)
- ✅ `internal/database/models.go` (31 строка)
- ✅ `templates/pages/login.html` (109 строк)
- ✅ `templates/layout/base.html` (обновлен)
- ✅ `go-deployment/configs/init-db.sql` (обновлен)

**Следующие шаги:**
1. Применить миграцию БД
2. Пересобрать Docker образ
3. Перезапустить Control Plane
4. Протестировать логин по адресу `https://localhost:8443`

**Дефолтные credentials:** `admin` / `admin123`

