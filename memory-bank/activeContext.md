# Active Context - Текущая работа

## 🎯 Текущая задача

### Расширение прав Org Admin

**Цель:** Org Admin должен иметь возможность управлять пользователями в своих организациях.

**Статус:** ✅ Завершено (2026-11-13)

## 📝 Недавние изменения

### 1. Создание пользователей для Org Admin

**Файлы:**
- `control-plane-go/internal/api/rest/handlers_users.go`
- `control-plane-go/internal/database/users.go`
- `control-plane-go/templates/pages/settings_new.html`
- `control-plane-go/templates/partials/user_modals.html`

**Изменения:**
- ✅ Org Admin может создавать пользователей в своих организациях
- ✅ Проверка доступа к организациям
- ✅ Org Admin НЕ может создавать Global Admin
- ✅ Обязательное указание организации для Org Admin
- ✅ Автоматическое добавление пользователя в организацию с ролью
- ✅ Проверка уникальности email (добавлена функция `GetUserByEmail`)
- ✅ Вкладка Users видна для Org Admin
- ✅ Список пользователей фильтруется по организациям Org Admin

### 2. Создание API Keys для Org Admin

**Файлы:**
- `control-plane-go/internal/api/rest/handlers_apikeys.go`
- `control-plane-go/internal/database/api_keys.go`

**Изменения:**
- ✅ Org Admin может создавать API keys для своих организаций
- ✅ Фильтрация списка API keys по организациям
- ✅ Проверка доступа при создании/удалении keys

### 3. Выполнение команд для Org Admin

**Файлы:**
- `control-plane-go/internal/api/rest/handlers_commands.go`

**Изменения:**
- ✅ Org Admin может выполнять команды на агентах своих организаций
- ✅ Фильтрация агентов по доступным организациям
- ✅ Проверка прав перед выполнением команды

### 4. Управление сервисами для Org Admin

**Файлы:**
- `control-plane-go/internal/api/rest/handlers_services.go`

**Изменения:**
- ✅ Org Admin может управлять сервисами в своих организациях
- ✅ Создание, старт, стоп сервисов
- ✅ Фильтрация по организациям

## 🔑 Принятые решения

### 1. Двухуровневая система ролей
- **Global roles** (admin, user, viewer) - системный уровень
- **Organization roles** (org_admin, org_user, org_viewer) - уровень организации
- Пользователь может иметь разные роли в разных организациях

### 2. Org Admin ограничения
- Не может создавать Global Admin
- Не может видеть пользователей других организаций
- Не может создавать глобальные организации
- Может управлять только своими организациями

### 3. Изоляция данных
- Все ресурсы привязаны к `tenant_id`
- Ресурсы могут быть привязаны к `organization_id`
- Фильтрация на уровне БД и API

### 4. API Keys привязаны к организациям
- Агент регистрируется в организации API key
- Org Admin может создавать keys только для своих организаций
- Global Admin может создавать глобальные keys

## 🧪 Тестовые пользователи

### admin
- **Role:** admin (Global Admin)
- **Organizations:** Видит все
- **Права:** Полный доступ ко всей системе

### test3
- **Role:** user (Global User)
- **Organizations:** 
  - Client A (org_admin)
  - Client B (org_admin)
  - test1 (org_admin)
- **Права:** Управление своими организациями

### test4
- **Role:** user (Global User)
- **Organizations:**
  - Client A (org_user)
- **Права:** Доступ к ресурсам Client A (без управления)

### test5
- **Role:** user (Global User)
- **Organizations:**
  - test1 (org_user)
- **Права:** Доступ к ресурсам test1

## 📋 Следующие шаги

### В работе
- 🔄 Тестирование агентов с новыми API keys
- 🔄 Проверка всех RBAC правил

### Планируется
- 📋 Update/Delete пользователей для Org Admin
- 📋 Более детальное управление правами (read/write)
- 📋 Audit log для действий Org Admin
- 📋 Notifications для Org Admin
- 📋 Dashboards для Org Admin

## 🐛 Известные проблемы

### Решенные
- ✅ Org Admin не видел вкладку Users - исправлено
- ✅ Org Admin видел всех пользователей - исправлено (добавлена фильтрация)
- ✅ Не было проверки уникальности email - добавлена функция `GetUserByEmail`
- ✅ Ошибка типов в SQL (UUID vs text) - исправлено с `::text`

### В процессе
- Нет активных проблем

## 📚 Документация

### Созданные файлы
- ✅ `.clinerules` - правила работы с проектом
- ✅ `memory-bank/projectbrief.md` - обзор проекта
- ✅ `memory-bank/systemPatterns.md` - архитектура и паттерны
- ✅ `memory-bank/techContext.md` - технический стек
- ✅ `memory-bank/activeContext.md` - текущий файл
- 📋 `memory-bank/progress.md` - планируется

## 🔄 Git Status

**Последний commit:** (будет создан после завершения документации)
```
feat: добавлена полная документация проекта и расширены права org_admin
- Создание пользователей для org_admin
- Проверка уникальности email
- Фильтрация пользователей по организациям
- Полная документация в memory-bank/
```
