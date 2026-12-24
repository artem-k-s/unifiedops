# PILOT-01.3 — Audit writer, read API and access model

Статус: **архитектурное предложение, переработанное по результатам независимого Review. Реализация не начата и до согласования запрещена.**
Ревизия 2 (2026-12-24): закрыты все десять замечаний Review; решения владельца зафиксированы как принятые.

База: `main cb1f91a`, миграция `027` (audit v1), пакет `control-plane-go/internal/audit` (PILOT-01.1) и его проекция `EventRow` (PR #63).
Номер `028` пропущен, `029` принадлежит PR #62, поэтому новая миграция — **`030`**, и она не создаётся, пока PR #62 не принят и не слит.

## 0. Решения владельца, принятые как ограничения дизайна

| Решение | Следствие для дизайна |
| --- | --- |
| Отдельная роль `auditor` | новая глобальная роль только на чтение; добавляется в `auth` и в проверки |
| `operator`/`viewer` без доступа к аудиту по умолчанию | аудит не читается этими ролями; отказ не «смягчается» позже без нового решения |
| Хеш-цепочка отложена, требование внешнего неизменяемого архива сохраняется | в MVP нет `prev_hash`; неизменяемость обеспечивается правами, триггерами и внешней копией; остаточный риск фиксируется явно |
| Retention ≥ 90 суток, автоматическое удаление выключено | нет фоновой задачи удаления; есть только owner-функция с полом 90 суток |
| Backfill запрещён, legacy-история сохраняется | `audit_log` остаётся читаемой историей, `audit_events` начинается с даты cutover |
| Окно чтения по умолчанию 7 суток, максимум 90 | диапазон ограничен и в API, и в SQL |

## 1. Цель и не-цели

Цель: привилегированные действия становятся неизменяемым, читаемым аудитом с корректной областью видимости и без потери событий при сбоях.

Не входит: доставка из `audit_outbox` во внешние системы, шифрование полей, свободный текстовый поиск, экспорт, удаление исторического `audit_log`.

## 2. Ограничения, определяющие дизайн

1. `audit_events` append-only; `unifiedops_app` имеет только колоночный `INSERT`, без `SELECT`/`UPDATE`/`DELETE` (027).
2. `audit_action` CHECK из 027 разрешает три действия и фиксирует `metadata` для каждого.
3. Действующий аудит пишется в `audit_log`: **12 рабочих `INSERT`** (`internal/database/agent_management.go` ×2, `bootstrap_admin.go`, `queries.go:506`, `service_restart.go` ×2, `trivy.go`, `trivy_exceptions.go` ×2, `trivy_host.go`, `trivy_sbom.go`) плюс `internal/api/grpc/service_restart.go:238` и один тестовый.
4. RBAC: глобальные роли `admin`/`operator`/`viewer`, роли организаций в `user_organizations.role`, область чтения — `readViewerID`/`readOrganization`.
5. `audit.Input` запрещает маршалинг невалидированного ввода: идентичность нельзя взять из тела запроса.

## 3. Модель записи

### 3.1 Контракт

```go
// internal/audit/writer.go
type Writer struct{}

// Append пишет событие В ТРАНЗАКЦИИ ВЫЗЫВАЮЩЕГО. Возвращает ErrConflict только
// для конфликтующего повтора; повтор идентичного события считается успехом.
func (w Writer) Append(ctx context.Context, tx pgx.Tx, e Event, requestID string) error
```

- `Append` принимает `pgx.Tx`, а не пул: отдельная транзакция допускает «действие без аудита».
- Запрещены `defer`-запись после коммита, goroutine, канал и «best effort».
- `request_id` заполняет writer (идентификатор запроса, не операции); `EventRow` его не заполняет.
- Значения полей — только перечисления пакета; `metadata` — только разрешённые значения.

### 3.2 Идемпотентность без продолжения aborted transaction

**Проблема.** После `23505` транзакция PostgreSQL переходит в состояние `aborted`: любая следующая команда возвращает `25P02`, поэтому «поймать 23505 и затем выполнить SELECT» невозможно без отката к точке сохранения. Обычный `BEGIN … INSERT … ROLLBACK` внутри чужой транзакции тоже недопустим.

**Принятое решение — одна атомарная инструкция, без обработки `23505`:**

```sql
INSERT INTO public.audit_events (
    schema_version, event_id, occurred_at, correlation_id, operation_id,
    actor_type, actor_id, tenant_id, organization_id, target_type, target_id,
    action, result, reason_code, source, metadata, request_id)
VALUES (...)
ON CONFLICT (event_id) DO NOTHING
RETURNING encode(public.audit_event_digest(event_id), 'hex') AS stored_digest
```

- Если строка вставлена — `RETURNING` возвращает дайджест вставленного события: повтор не требуется.
- Если строка уже была — `RETURNING` пуст; **`23505` не возникает**, поэтому транзакция остаётся рабочей и последующие команды допустимы. Это и есть требование Review №1: идемпотентность без продолжения aborted transaction.
- Дополнительно на всякий случай `SAVEPOINT` не используется: он без нужды усложняет вложенность.

**Путь повтора:**

1. `ON CONFLICT DO NOTHING RETURNING` не вернул строку.
2. Writer читает сохранённый дайджест через `public.audit_event_digest($1)` (§3.3) — это не широкий `SELECT`, а функция с фиксированным контрактом.
3. Если дайджест совпадает с дайджестом нового события — повтор идентичного события, `Append` возвращает `nil` (идемпотентный успех).
4. Если не совпадает — `ErrConflict`; вызывающий обязан откатить транзакцию и вернуть `Internal`. Конфликтующий повтор никогда не превращается в успех.

Так закрыто Review №1 и одновременно №3: сравнение идёт по **полному значимому содержимому**, а не по `event_id`.

### 3.3 Проверка идемпотентности без широкого SELECT

Приложению `SELECT` не выдаётся. Вместо этого миграция `030` добавляет функцию:

```sql
CREATE FUNCTION public.audit_event_digest(p_event_id uuid)
RETURNS bytea
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT sha256(convert_to(concat_ws(E'\x1f',
        e.schema_version::text, e.event_id::text, e.occurred_at::text,
        e.correlation_id::text, e.operation_id::text,
        e.actor_type, coalesce(e.actor_id::text, ''), coalesce(e.tenant_id::text, ''),
        coalesce(e.organization_id::text, ''), e.target_type, coalesce(e.target_id::text, ''),
        e.action, e.result, coalesce(e.reason_code, ''), e.source, e.metadata::text,
        coalesce(e.request_id, '')), 'UTF8'))
    FROM public.audit_events e
    WHERE e.event_id = p_event_id;
$$;
REVOKE ALL ON FUNCTION public.audit_event_digest(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.audit_event_digest(uuid) TO unifiedops_app;
```

- `SECURITY DEFINER` с **фиксированным `search_path = pg_catalog, pg_temp`** (Review №9), иначе вызывающий может подменить объекты через свой `search_path`.
- Права минимальны: одна функция, один аргумент, стабильный результат; `PUBLIC` лишён `EXECUTE`.
- Функция возвращает **только** производное значение. Прямого доступа к строкам у приложения нет, утечки полей нет.
- Дайджест покрывает все 16 полей контракта плюс `request_id`; разделитель `0x1f` исключает склейку значений. `metadata` участвует своим каноническим `text`.
- Функция помечена `STABLE` и читает одну строку по первичному ключу; стоимость — один index lookup.

### 3.4 Разрешение идентичности

| Источник | actor_type | Правило |
| --- | --- | --- |
| Веб/REST сессия | `user` | `auth.GetUserFromContext`; `tenant_id` из сессии; `organization_id` только при проверенной организации |
| gRPC-агент | `agent` | mTLS + `enrollmentIdentity`; tenant/org из проверенной записи агента |
| До входа | `unknown` | только `auth.login`, `result != success`, все ID NULL |
| Фоновый процесс/обслуживание | `service` | `actor_id`/`tenant_id` NULL, `target_type = 'maintenance'`; требует расширения CHECK в `030` |

### 3.5 Разделение аудита успеха и аудита отказа

Review №10 выполняется двумя независимыми путями:

**A. Аутентификация (включая неуспешную).** Событие `auth.login` пишется всегда:
- `attempt` — до проверки пароля, если запрос дошёл до обработчика;
- `denied` + `reason_code='invalid_credentials'` — при неверной паре;
- `denied` + `reason_code='forbidden'` — при запрете по политике (заблокирован, лимит);
- `success` — только после установления сессии.

Неуспешная аутентификация не атрибутируется пользователю: `actor_type='unknown'`, все идентификаторы NULL. Попытка «привязать» введённый логин к `actor_id` запрещена — иначе аудит сам создаёт утечку и ложное обвинение.

**B. Авторизованные действия.** Пишутся и успех, и отказ:
- отказ в доступе к существующему ресурсу — `denied` + `forbidden`, с `target_id`;
- отказ из-за отсутствия ресурса в области видимости — **событие не пишется**, чтобы не подтверждать существование чужих объектов (совпадает с `404` в API);
- сбой выполнения — `failed` + `internal_error`.

Разделение важно для отчётности: успешные действия — это «что произошло», отказы аутентификации — «кто пытался». Смешение делает журнал непригодным для разбора инцидентов.

## 4. Политика ошибок

- **Fail-closed** для всех привилегированных действий: вход (включая успешный), смена роли, утверждение агента, перезапуск службы, импорт Trivy, ключи API, исключения Trivy, организации и членство. Ошибка аудита → транзакция откатывается, действие не происходит, клиент получает `500`.
- Запрещены `_ = tx.Exec(...)`, «лог и продолжай», запись после коммита.
- Ошибка аудита не маскируется под отказ авторизации: `Internal` и `PermissionDenied` различаются.
- **Атомарность (Review №6).** Гарантия обеспечивается тем, что `Append` выполняется на том же `pgx.Tx`, что и изменение. Проверяется тестом, который ломает вставку аудита внутри транзакции (например, `BEFORE INSERT` триггером, возвращающим исключение) и затем проверяет: строки действия нет, события нет, ответ `500`. Второй тест ломает изменение действия после успешной вставки аудита и ожидает отката обоих.

## 5. Неизменяемость и её совместимость с retention

Слои:

1. **Права.** `REVOKE UPDATE, DELETE, TRUNCATE ON audit_events, audit_outbox FROM PUBLIC`; приложению — только колоночный `INSERT`.
2. **Триггер неизменяемости (030).** `BEFORE UPDATE OR DELETE ON audit_events` поднимает исключение, **кроме** случая, когда сессия помечена процедурой retention.

Review №4: триггер и retention не должны противоречить друг другу. Принятое решение — не отключать триггер и не выдавать `DELETE` приложению, а разрешить удаление только внутри owner-функции:

```sql
CREATE FUNCTION public.prune_audit_events(p_before timestamptz, p_limit integer DEFAULT 1000)
RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE floor_time timestamptz := statement_timestamp() - interval '90 days'; removed integer;
BEGIN
    IF p_before > floor_time THEN
        RAISE EXCEPTION 'retention floor is 90 days';
    END IF;
    IF p_limit IS NULL OR p_limit < 1 OR p_limit > 5000 THEN
        RAISE EXCEPTION 'retention batch must be between 1 and 5000';
    END IF;
    PERFORM set_config('unifiedops.audit_retention', 'on', true);   -- true = local to this transaction
    WITH doomed AS (
        SELECT event_id FROM public.audit_events
        WHERE occurred_at < least(p_before, floor_time)
        ORDER BY occurred_at LIMIT p_limit FOR UPDATE
    )
    DELETE FROM public.audit_events e USING doomed d WHERE e.event_id = d.event_id;
    GET DIAGNOSTICS removed = ROW_COUNT;
    PERFORM set_config('unifiedops.audit_retention', 'off', true);
    -- Само удаление тоже остаётся наблюдаемым: пишем событие обслуживания.
    INSERT INTO public.audit_events (schema_version, event_id, occurred_at, correlation_id, operation_id,
        actor_type, target_type, action, result, source, metadata)
    VALUES (1, gen_random_uuid(), statement_timestamp(), gen_random_uuid(), gen_random_uuid(),
        'service', 'maintenance', 'maintenance.retention', 'success', 'rest',
        jsonb_build_object('removed', removed));
    RETURN removed;
END;
$$;
REVOKE ALL ON FUNCTION public.prune_audit_events(timestamptz, integer) FROM PUBLIC;
```

Триггер проверяет только локальный флаг:

```sql
IF current_setting('unifiedops.audit_retention', true) = 'on' AND TG_OP = 'DELETE' THEN
    RETURN OLD;   -- разрешено только внутри owner-функции
END IF;
RAISE EXCEPTION 'audit_events is append-only' USING ERRCODE = '42501';
```

Свойства решения: `PUBLIC` не имеет `EXECUTE`; флаг выставляется только внутри функции и только на её транзакцию; пол 90 суток проверяется в SQL; пакет ограничен; удаление фиксируется событием `maintenance.retention`. Автоматического вызова нет — только вручную владельцем, как решил владелец.

Остаточный риск фиксируется явно: владелец БД или суперпользователь может отключить триггер и изменить историю. Компенсация — внешний неизменяемый архив (обязательное требование владельца); хеш-цепочка **отложена** и в MVP не реализуется.

## 6. Read API

### 6.1 Эндпоинты

| Метод | Путь | Назначение |
| --- | --- | --- |
| `GET` | `/api/v1/audit/events` | список с фильтрами и keyset-пагинацией |
| `GET` | `/api/v1/audit/events/{event_id}` | карточка события |
| `GET` | `/audit` | HTML-список |
| `GET` | `/audit/{event_id}` | HTML-карточка |

Фильтры: `from`, `to`, `action`, `result`, `reason_code`, `actor_type`, `actor_id`, `target_type`, `target_id`, `organization_id`, `correlation_id`, `request_id`, `cursor`.

### 6.2 Ограничение диапазона (Review №8)

- `from` по умолчанию — `now() - 7 дней`; `to` по умолчанию — `now()`.
- **Максимальный диапазон одного запроса — 90 суток.** `to - from > 90 days` → `400` с явным сообщением, а не «молча обрезаем».
- `from > to` → `400`; значение старше 90 суток принимается, если весь диапазон укладывается в лимит.
- `limit` по умолчанию 50, максимум 200; больше → `400`.
- Keyset по `(occurred_at DESC, event_id DESC)`, курсор — непрозрачный base64; `OFFSET` не используется.
- Таймаут запроса 5 с. Никакой параметр запроса не может расширить область видимости.

### 6.3 Область видимости

Правило №1: фильтр по `tenant_id` из сессии ставится в SQL **всегда и первым**. Пост-фильтрация в Go запрещена.

| Роль | Что видит |
| --- | --- |
| `admin` | все события своего tenant, включая `organization_id IS NULL` |
| `auditor` (новая, только чтение) | все события своего tenant, включая `organization_id IS NULL`, **и только `actor_type='service'` с `tenant_id IS NULL`** (см. ниже) |
| администратор организации (`user_organizations.role='org_admin'` и глобальная роль не ниже `operator`) | только события своих организаций; события с `organization_id IS NULL` **не видны** |
| `operator`, `viewer` | доступа нет |
| все остальные | `404` |

**События с `tenant_id IS NULL` (Review №5).** Это события обслуживания (`actor_type='service'`), у которых нет владельца-tenant. Они:

- видны **только** роли `auditor` при доступе к аудиту «всех tenant» через отдельно авторизованный экран, и только при явном разрешении в конфигурации (`AUDIT_GLOBAL_SERVICE_EVENTS=true`);
- **никогда** не видны администратору или администратору организации;
- в обычном списке tenant-аудита не появляются даже у `auditor`, если флаг выключен.

SQL-условие для этого пути отдельное и не смешивается с основным: `(tenant_id = $tenant)` **или** (`$globalAuditor AND actor_type = 'service' AND tenant_id IS NULL`). Ветка `$globalAuditor` передаётся только когда роль `auditor` **и** флаг включён, и вычисляется на сервере, а не из параметров запроса.

Дополнительно: `auditor` не может писать, подтверждать, менять роли и перезапускать службы — маршруты записи закрыты `RequireWrite`/`RequireAdmin`, а `auditor` не входит ни в одну из этих групп.

## 7. Интеграция с `audit_log` и переход

Принцип: одна истина на момент времени, без двойной записи.

1. **Стадия 1 (эта подстадия):** writer + read API + RBAC. Новые действия — только в `audit_events`.
2. **Стадия 2:** перенос 12 call sites по модулям (login → role_change → agent.approve → agent_key → Trivy ×4 → service restart ×2), каждый — отдельный PR с негативными тестами. Здесь же закрывается **#64** (`auditServiceRestart`).
3. **Стадия 3:** `audit_log` — только чтение истории; дата отключения чтения — отдельное решение.
4. **Backfill запрещён** (решение владельца, ADR-0008): идентичность не фабрикуется. Граница audit v1 (дата cutover) показывается в UI.
5. **Учёт миграции 029 (Review №7).** `029` добавляет аддитивные колонки `service_restart_requests` и не входит в пилотный архив (см. `MIGRATION_REGISTRY.md`). Для `030` это означает: порядок применения — `013–026` → `027` → `029` → `030`; `030` не должен зависеть от колонок `029`; проверка свежей схемы и схемы после обновления выполняется тем же сравнением в `postgres15-smoke.sh`, куда добавляется `030`. Пока `029` не упакована, `030` также не упаковывается — оба номера получают один и тот же согласованный upgrade path.

## 8. Миграция 030

Файл `go-deployment/configs/migrations/030_audit_events_actions.sql`, forward-only, с проверкой предусловий по образцу 027 (схема 027 применена, `audit_events` существует, повтор отклоняется).

1. Расширение `audit_action` CHECK: `service.restart`, `agent_key.rotate`, `agent_key.revoke`, `trivy.import`, `trivy.exception.create`, `trivy.exception.revoke`, `organization.change`, `maintenance.retention` и допустимый `metadata` для каждого.
2. Ветка `actor_type='service'` в `audit_identity` CHECK (все ID NULL, `target_type='maintenance'`).
3. Триггеры неизменяемости и флаг retention (§5).
4. `audit_event_digest(uuid)` (§3.3) и `prune_audit_events(timestamptz, integer)` (§5): `SECURITY DEFINER`, фиксированный `search_path`, `REVOKE ALL … FROM PUBLIC`, точечные `GRANT`.
5. Индексы: `(tenant_id, organization_id, occurred_at DESC, event_id)` и `(tenant_id, action, occurred_at DESC, event_id)`.
6. Роль чтения `unifiedops_audit_reader` с `SELECT` только на `audit_events`; приложению `SELECT` не выдаётся.
7. Тот же блок в `init-db.sql` (паритет свежей схемы).
8. Реестр: `030 | AUDIT V1 READ/WRITE`.

Все функции — с `SET search_path = pg_catalog, pg_temp`; ни одна не наследует `search_path` вызывающего.

## 9. Тесты и критерии приёмки

### 9.1 Негативные

1. Чтение аудита другого tenant → `404`, ни одного поля события в ответе.
2. `org_admin` читает событие другой организации → `404`.
3. `auditor` на изменяющем маршруте → `403`, событие `success` не создаётся.
4. `operator`/`viewer` на чтении аудита → `404`.
5. События `tenant_id IS NULL` не видны `admin` и `org_admin`; видны только `auditor` при включённом флаге.
6. Приложение без `SELECT` не читает `audit_events` напрямую; `audit_event_digest` вызывается, но не возвращает полей.
7. `UPDATE`/`DELETE` строки → исключение триггера; строки не изменены; `DELETE` проходит только через `prune_audit_events`.
8. `prune_audit_events(now() - interval '30 days')` → исключение (пол 90 суток).
9. `limit=201` → `400`; `to - from > 90 суток` → `400`; `from > to` → `400`; битый курсор → `400`.
10. `tenant_id`/`organization_id` в query не расширяют область видимости.
11. Повтор `event_id` с другим содержимым → `ErrConflict`, транзакция откатывается; **повтор идентичного события → успех без `23505`**: транзакция остаётся рабочей, следующий оператор в той же транзакции выполняется.
12. `metadata` с неразрешённым ключом для действия → отказ до SQL.

### 9.2 Интеграционные (PostgreSQL 15)

1. Действие + событие в одной транзакции: оба видны после коммита.
2. Ошибка аудита → действие откатывается, обе строки отсутствуют, ответ `500`.
3. Ошибка изменения действия после успешной вставки аудита → откат обоих.
4. `ON CONFLICT DO NOTHING` на повторном `event_id`: `RETURNING` пуст, `23505` не возникает, транзакция не aborted, последующий `SELECT 1` в той же транзакции выполняется.
5. Дайджест: идентичное событие → совпадение; изменённое хотя бы в одном из 17 полей (16 + `request_id`) → различие. Проверяется по каждому полю.
6. Outbox: ровно одна строка `pending` на событие; удаление `pending` запрещено.
7. Keyset-пагинация: 3 страницы по 2 записи, без пересечений и пропусков, устойчива при равном `occurred_at`.
8. Retention: пол 90 суток, лимит партии, событие `maintenance.retention` создаётся; после удаления `audit_events` непуст.
9. Паритет схемы: свежая и обновлённая (`013…026 → 027 → 029 → 030`) схемы совпадают по колонкам, триггерам и правам.
10. Приложение предыдущей версии продолжает работать на новой схеме.

### 9.3 Критерии приёмки

- [ ] Ни одного «best effort» пути аудита; все вызовы внутри транзакции действия.
- [ ] Все 12 негативных и 10 интеграционных сценариев автоматизированы и падают при регрессии.
- [ ] Идемпотентность работает без `23505` и без aborted transaction (тест 9.2.4).
- [ ] Проверка повтора не даёт приложению `SELECT` (тест 9.1.6) и сравнивает полный дайджест.
- [ ] События с `tenant_id IS NULL` видны только авторизованному `auditor` при включённом флаге.
- [ ] `026`, `027` не изменены; `028` не создан; `029` не тронут; `030` применяется после `029`.
- [ ] `#64` закрыт переносом `auditServiceRestart` на writer.
- [ ] ADR-0009 (writer, RBAC, retention, отложенная хеш-цепочка и внешний архив).
- [ ] Независимые Security Review и Review архитектуры; merge — только по решению владельца.

## 10. Файлы, зависимости, миграции

Новые: `internal/audit/writer.go(+_test)`, `internal/audit/query.go(+_test)`, `internal/database/audit_events.go`, `internal/api/rest/handlers_audit.go`, `handlers_audit_web.go`, `templates/pages/audit.html`, `audit-detail.html`, `tests/integration/audit_events_test.go`, `go-deployment/configs/migrations/030_audit_events_actions.sql`, `memory-bank/decisions/ADR-0009-audit-writer-and-read-api.md`.

Изменяемые: `internal/auth/auth.go` (роль `auditor`, deny-by-default), `internal/api/rest/rest.go` (маршруты), `internal/api/rest/read_access.go` (область аудита), `go-deployment/configs/init-db.sql`, `go-deployment/README.md`, `docs/database/schema.md`, `docs/database/MIGRATION_REGISTRY.md`; позже — 12 call sites `audit_log`.

Зависимости: новых внешних модулей нет.

Порядок: `030` — только после приёмки и слияния PR #62.

## 11. Подтверждённые решения и остаток открытых вопросов

Владелец подтвердил:

| Решение | Значение |
| --- | --- |
| Роль `auditor` | отдельная глобальная роль, только чтение |
| `operator`/`viewer` | доступа к аудиту по умолчанию нет |
| Хеш-цепочка | отложена; требование внешнего неизменяемого архива сохранено |
| Retention | минимум 90 суток, **автоматическое удаление выключено**, партия — **1000 записей** за вызов |
| Backfill | запрещён; legacy-история `audit_log` сохраняется |
| Окно чтения | 7 суток по умолчанию, максимум 90 суток на запрос |
| `AUDIT_GLOBAL_SERVICE_EVENTS` | **`false`** по умолчанию |
| Cutover audit v1 | выполняется **в момент фактического переключения писателя**, не раньше |
| Номер миграции | **`030` зарезервирован за аудитом**; `031` — за мониторингом |

Открытым остаётся только один пункт, не блокирующий согласование: подтверждение самой стадии PILOT-01.3 и миграции `030` перед реализацией.
