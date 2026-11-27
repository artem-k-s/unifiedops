# Security Audit — Phase 0 Baseline

**Дата аудита:** 2026-11-27  
**Статус:** В процессе стабилизации

## 1. Аудит секретов из репозитория

### 1.1 Файлы в рабочей копии (не в Git)

#### ✅ `.env` — НЕ ОБНАРУЖЕН
- Файл `.env` отсутствует в корне проекта
- **Действие:** Не требуется

#### ⚠️ PKI Certificates — ПРИСУТСТВУЮТ локально
**Расположение:** `pki/ca/`, `pki/server/`, `pki/clients/`

**Обнаруженные файлы:**
- `pki/ca/ca-key.pem` — Root CA private key (3324 байт)
- `pki/server/server-key.pem` — Server private key (1732 байт)
- `pki/clients/agent-key.pem` — Agent private key (1706 байт)

**Дата создания:** 14.11.2026 (судя по timestamp файлов)

**Анализ:**
- Сертификаты НЕ закоммичены в Git (`.gitignore` исключает `*.pem`, `*.key`)
- CA Subject: `C=US, ST=California, L=San Francisco, O=AI-DevOps, CN=AI-DevOps Root CA`
- Validity: 10 лет (87600h)
- **Оценка:** Выглядят как dev/test сертификаты, не production

**Решение:**
- ✅ Если использовались только для локальной разработки — оставить как есть
- ❌ Если эти сертификаты применялись в production или доступном извне окружении — **НЕМЕДЛЕННАЯ РОТАЦИЯ ОБЯЗАТЕЛЬНА**

**ACTION REQUIRED:**
```
Пользователь должен подтвердить:
1. Использовались ли эти сертификаты в production? (да/нет)
2. Копировались ли приватные ключи на другие серверы? (да/нет)
3. Имели ли доступ к этим файлам третьи лица? (да/нет)

Если хотя бы на один вопрос ответ "да" — ротация обязательна.
```

### 1.2 Git History проверка

**Проверено:**
- `.env` никогда не был закоммичен
- `*.pem` и `*.key` файлы не обнаружены в Git history

**Статус:** ✅ Чисто

### 1.3 Inline credentials в конфигурациях

#### ⚠️ `go-deployment/docker-compose.yml`

**Обнаруженные значения:**
```yaml
POSTGRES_PASSWORD: aidevops_pass_123
JWT_SECRET: change_this_in_production
GF_SECURITY_ADMIN_PASSWORD: admin_change_me
```

**Оценка:** Явные placeholder значения для dev/test окружений

**Статус:** 
- ❌ Небезопасно для production
- ✅ Приемлемо для локальной разработки

**Решение Phase 0:**
- Externalize в `.env` (не коммитить)
- Создать `.env.example` с placeholders ✅ ВЫПОЛНЕНО
- Добавить Docker secrets для production
- Документировать процедуру генерации secure secrets

---

## 2. Критические находки безопасности

### 2.1 ❌ CRITICAL: Arbitrary shell execution
**Файл:** `infra-agent-go/internal/executor/executor.go:24-30`

**Проблема:** Выполнение произвольных команд через `sh -c` / `powershell -Command`

**Риск:** Прямой вектор атаки для compromised agent или украденного API key

**ACTION:** Блокировать до реализации typed operations (Phase 0)

### 2.2 ❌ CRITICAL: Default API key fallback
**Файл:** `infra-agent-go/internal/commands/processor.go:40-44`

**Проблема:** Hardcoded fallback `aidevops_default_agent_key_change_me_in_production`

**Риск:** Известный credential для всех установок

**ACTION:** Удалить fallback, требовать explicit configuration (Phase 0)

### 2.3 ⚠️ HIGH: Fixed default tenant в agent registration
**Файл:** `control-plane-go/internal/api/grpc/server.go:174`

**Проблема:** Все агенты регистрируются в tenant `00000000-0000-0000-0000-000000000001`

**Риск:** Невозможность multi-tenant isolation

**ACTION:** Добавить tenant scope verification (Phase 0), enrollment token (Phase 1)

### 2.4 ⚠️ HIGH: Hostname-based agent lookup без tenant scope
**Файл:** `control-plane-go/internal/api/grpc/server.go:131`

**Проблема:** `SELECT ... WHERE hostname = $1` без `AND tenant_id = $2`

**Риск:** Cross-tenant agent spoofing

**ACTION:** Добавить tenant_id в WHERE clause (Phase 0)

### 2.5 ⚠️ HIGH: Отсутствие gRPC authz interceptor

**Проблема:** mTLS transport сам по себе не авторизует agent для конкретных операций

**ACTION:** Добавить UnaryInterceptor для проверки agent identity (Phase 0)

### 2.6 ⚠️ HIGH: TLS disabled by default
**Файл:** `control-plane-go/cmd/server/main.go:196`

**Проблема:** `EnableTLS: getEnvBool("ENABLE_TLS", false)`

**ACTION:** Требовать TLS для PRODUCTION=true environments (Phase 0)

### 2.7 ⚠️ MEDIUM: Cookie Secure=false
**Файл:** `control-plane-go/internal/auth/auth.go:168`

**Проблема:** Hardcoded `Secure: false`

**ACTION:** Динамически устанавливать на основе ENABLE_TLS (Phase 0)

### 2.8 ⚠️ MEDIUM: CORS wildcard
**Файл:** `control-plane-go/cmd/server/main.go:74`

**Проблема:** `AllowedOrigins: []string{"*"}`

**ACTION:** Explicit allowlist из environment variable (Phase 0)

### 2.9 ⚠️ MEDIUM: http.DefaultClient без timeout/TLS policy
**Файл:** `infra-agent-go/internal/commands/processor.go`

**Проблема:** Используется `http.DefaultClient` без настроенного timeout и TLS MinVersion

**ACTION:** Dedicated HTTP client с timeout и MinTLS=1.3 (Phase 0)

---

## 3. Вопросы для пользователя

**ТРЕБУЕТСЯ ОТВЕТ:**

1. **PKI Certificates:** Использовались ли сертификаты из `pki/` в production или доступном извне окружении?
   - [ ] Нет, только локальная разработка
   - [ ] Да, использовались в тестовой среде с доступом извне
   - [ ] Да, использовались в production

2. **Database:** Пароль `aidevops_pass_123` использовался в реальном deployment?
   - [ ] Нет
   - [ ] Да, только в изолированной dev среде
   - [ ] Да, в доступной среде

3. **API Keys:** Есть ли агенты, использующие default API key `aidevops_default_agent_key_change_me_in_production`?
   - [ ] Нет, агенты не запущены
   - [ ] Да, но только в локальной сети
   - [ ] Да, и они доступны извне

**На основе ответов будет определён scope ротации секретов.**

**См. также:** `docs/SECRET_ROTATION_GUIDE.md` для процедур ротации.

---

## 4. Статус Phase 0 — Security Baseline

### Выполнено:
- ✅ Аудит локальных файлов
- ✅ Проверка Git history
- ✅ Идентификация inline credentials
- ✅ Создание `.env.example`
- ✅ Документация критических находок

### В процессе:
- 🔄 Блокировка arbitrary execution
- 🔄 Удаление default API key
- 🔄 Исправление tenant scope
- 🔄 gRPC authz interceptor
- 🔄 TLS/Cookie/CORS hardening
- 🔄 Externalized secrets для deployment

### Следующий этап:
После завершения Phase 0 — переход к Phase 1 (Domain Foundation) с полной реализацией secure enrollment и typed operations.

---

## 5. Следующие шаги

1. ✅ Пользователь отвечает на вопросы о секретах
2. При необходимости — ротация по `SECRET_ROTATION_GUIDE.md`
3. Переход к пункту 2 плана Phase 0 — блокировка shell execution
4. Пункт 3 — удаление default API key
5. Пункты 4-9 — остальные security fixes
6. Верификация и тестирование

**Файлы для reference:**
- `.env.example` — шаблон конфигурации
- `docs/SECRET_ROTATION_GUIDE.md` — процедуры ротации (будет создан)
- `docs/SECURITY_BLOCKERS.md` — документация блокировок (будет создан)
