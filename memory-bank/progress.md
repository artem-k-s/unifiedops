# UnifiedOps — журнал реализации

Актуальные статусы функций на 7 декабря 2026 года приведены в [карте возможностей](../docs/FEATURES.md). Ниже — результаты по датам и исходный аудит.

## Персистентность аудита (027) · DONE · 2026-12-24

- **IMPLEMENTED** — миграция `027_audit_persistence.sql` переводит журнал на неизменяемый снимок audit v1: таблицы `audit_events` и `audit_outbox` с триггером `enqueue_audit_event`, снятие трёх внешних ключей `audit_log` и удаление `cleanup_old_audit_logs()`. Повторное применение отклоняется, свежая схема в `init-db.sql` содержит тот же блок. Влито в main через [PR #64](https://github.com/artem-k-s/unifiedops/pull/64), [CI 51617318033](https://github.com/artem-k-s/unifiedops/actions/runs/51617318033) зелёный. [Схема](../docs/database/schema.md#audit_events-и-audit_outbox) · [Порядок обновления](../go-deployment/README.md#персистентность-аудита-027) · [ADR-0008](decisions/ADR-0008-audit-persistence.md)
- **VERIFIED** — на PostgreSQL 15: обновление legacy → `013…026` → `027`, отказ повтора, идентичность схемы свежей установки и обновления, неизменяемость событий при удалении агента/пользователя/tenant, очередь `pending`, пять негативных ограничений, колоночные права роли без `SELECT`/`UPDATE`.
- **OPEN** — писатель и API чтения аудита в пакет не входят; QA-01…03 остаются на следующей подстадии.

## UO-0259 · DONE · 2026-12-13

Владелец принял [#33](https://github.com/artem-k-s/unifiedops/pull/33). main c010ecc, [CI 5/5](https://github.com/artem-k-s/unifiedops/actions/runs/49071597105). Допуск ARM64 остаётся в [#18](https://github.com/artem-k-s/unifiedops/issues/18).

## Чистое развёртывание, 2026-12-07

- **VERIFIED** — базовая сборка и запуск Compose на пустой PostgreSQL, HTTPS, создание первого администратора, вход, создание организации, выпуск ключа и одобрение агента. Инвентарь получен по mTLS и прочитан через REST. SQL-схема включена в образ с явными правами для пользователя PostgreSQL. [Быстрый старт](../QUICKSTART.md)
- **VERIFIED** — отдельный стек мониторинга принял метрику агента через OTLP в Prometheus и трассу в Jaeger. Grafana автоматически получила три источника. Резервная копия Compose восстановлена в новую БД с сохранением администратора и инвентаризации и без прежних сессий. [Мониторинг](../go-deployment/README.md#мониторинг) · [Резервное копирование](../docs/database/backup-restore.md)
- **IMPLEMENTED** — сборочный BuildKit secret для доверенного CA, безопасная генерация PKI, обновлённый установщик Linux и удаление встроенных ключей из проверочных скриптов. [Развёртывание](../go-deployment/README.md) · [Настройка агента](../docs/agent/configuration.md)

## Запуск и восстановление, 2026-12-07

- **VERIFIED** — сценарий регистрации, инвентаризации и отзыва ключа прошёл с `-race` после увеличения тайм-аута теста. Собранный образ Control Plane прошёл проверку `/health` и страницы входа по HTTPS с одноразовой PostgreSQL. [План тестирования](../docs/development/TEST_PLAN.md#полный-go-прогон-с-postgresql)
- **VERIFIED** — после восстановления новой БД доступны SBOM, исключения и отчёт хоста, триггеры работают, веб-сессии начинаются заново. Устаревший JSON-вход возвращает `410 Gone`. В HTTP-проверке проверяются стандартный формат ошибки и отсутствие выдачи сессии. [Руководство](../docs/database/backup-restore.md)

## Свежесть наблюдений в каталоге, 2026-12-07

- **IMPLEMENTED** — API и каталог умеют показывать и фильтровать наблюдения из последнего и более ранних снимков. Частичный снимок и переключение фильтра проверены в Chromium. [REST API](../docs/api/control-plane-rest-api.md#get-assets)

## Исправления Trivy, 2026-12-07

- **IMPLEMENTED** — общий список исправлений образов и хостов с фильтрами, ссылками на находки и группировкой по версии. Подтверждены сроки исключений, актуальность состава хоста и реальный сценарий в Chromium. [Планирование исправлений](../docs/security/trivy-image-import.md#планирование-исправлений)

## Нагрузочная проверка каталога, 2026-12-07

- **VERIFIED** — 1000 агентов, 106 601 актив и 12 000 находок. Финальный прогон смешанных чтений под восемью клиентами дал p95 284,5 мс, список исправлений образов — p95 117,8 мс. Перенос базы с версии `012` на `024` сохранил старые активы и доступ агента с прежним ключом. [Показатели и запуск теста](../docs/development/FLEET_PERFORMANCE.md)

## Отчёты Trivy для хостов, 2026-12-07

- **IMPLEMENTED** — импорт и просмотр rootfs по точному набору пакетов. Подтверждены 45 пакетов APK и 1441 пакет dpkg, отрицательная сверка архитектуры и отметка исторического отчёта. Миграция `024` проверена на прежней схеме. [Импорт отчёта хоста](../docs/security/trivy-host-import.md)

## Пакеты Alpine, 2026-12-07

- **IMPLEMENTED** — инвентаризация APK из `/lib/apk/db/installed`. Проверены неполные записи и сквозной сбор 45 пакетов на изолированном Alpine с совпадением данных Trivy rootfs. [Инвентаризация хоста](../docs/agent/configuration.md#host-inventory)

## Временные исключения Trivy, 2026-12-07

- **IMPLEMENTED** — решения с причиной, сроком и аудитом, история и отзыв. Проверены конкуренция, истечение, изменившаяся версия и изоляция. Chromium подтвердил создание и отзыв для реального отчёта. [Руководство](../docs/security/trivy-image-import.md#временные-исключения-для-находок)

## Инвентаризация SNMPv3, 2026-12-07

- **IMPLEMENTED** — устройство, IF-MIB и связи портов в пределах организации шлюза. Проверены authPriv, отказ от неполной таблицы, сохранение прежних наблюдений, повтор миграции `022` и браузерные переходы к порту. [Решение ADR-0006](decisions/ADR-0006-snmp-inventory-gateway.md)

## Просмотр состава образа, 2026-12-07

- **IMPLEMENTED** — страница состава и REST с поиском, разбивкой на страницы, лицензиями и сопоставлением с последним отчётом Trivy. Пройдены проверка доступа и браузерный сценарий с реальным CycloneDX. [REST API](../docs/api/control-plane-rest-api.md#get-assetsassetidsoftware)

## CycloneDX SBOM для Docker-образов, 2026-12-07

- **IMPLEMENTED** — импорт и чтение состава с изоляцией организации, проверкой digest и аудитом. Реальный документ Trivy импортирован после двукратного применения миграции `021`. Проверена запись только с правами на организацию. [Импорт CycloneDX](../docs/security/trivy-image-import.md#состав-образа-в-cyclonedx)

## Карточка актива, 2026-12-07

- **IMPLEMENTED** — свойства, свежесть наблюдения, связанные активы и переходы по графу. Проверены постраничная выдача, отказ при смене организации и переходы на карточки ESXi, ВМ и образов в Chromium. [REST API](../docs/api/control-plane-rest-api.md#get-assetsassetid)

## Инвентаризация VMware, 2026-12-07

- **IMPLEMENTED** — сбор видимых хостов и ВМ одного vCenter. Симулятор подтвердил TLS, доставку агентом через mTLS и связь ВМ с хостом. Проверены перенос ВМ, пропуск раздела при ошибке, выбытие объектов, область организации и повтор миграции `020`. [Решение ADR-0005](decisions/ADR-0005-vmware-inventory-gateway.md)

## Каталог активов, 2026-12-07

- **IMPLEMENTED** — поиск, фильтры и страницы по ключу наблюдения. Проверены одинаковые отметки времени, изоляция отозванного членства и чужих tenant, переходы по каталогу в Chromium. [REST API](../docs/api/control-plane-rest-api.md#get-assets)

## Локальные интерфейсы в графе, 2026-12-07

- **IMPLEMENTED** — интерфейсы с собственным UUID, атрибутами и связью с хостом. Проверены частичный и пустой отчёты, восстановление UUID, смена организации и двукратное применение миграции `018` на прежней схеме. [Схема графа](../docs/database/schema.md#inventory_assets-и-inventory_relationships)

## Учётные данные Compose, 2026-12-05

- **VERIFIED** — Compose отклоняет запуск без пароля PostgreSQL или Grafana. Подключение Control Plane к PostgreSQL проверено с паролем со специальными символами. [Настройка Compose](../go-deployment/README.md#1-build-and-start)

## Порядок обновления PostgreSQL, 2026-12-05

- **VERIFIED** — миграции `013`–`017` дважды применены к базе со схемой `012`. Сохранились UUID актива из старого снимка и доступ агента с прежним ключом организации. После обновления проверены Trivy и обе страницы через HTTPS. [Порядок обновления](../go-deployment/README.md#схема-postgresql-и-порядок-обновления)

## Просмотр инвентаризации, 2026-12-05

- **IMPLEMENTED** — страница снимка агента показывает данные системы, счётчики служб, пакетов и Docker и реальные локальные интерфейсы. Проверены пустое состояние и изоляция организаций по HTTPS. [Инвентаризация](../docs/api/control-plane-rest-api.md#get-agentsidinventory)

## Резервное копирование, 2026-12-05

- **IMPLEMENTED** — резервная копия PostgreSQL и восстановление в новую БД. Проверены восстановление графа и отчётов Trivy, работа триггеров, сохранение исходного архива и отказ при повторном восстановлении в существующую БД. Строки веб-сессий исключены. [Руководство](../docs/database/backup-restore.md)

## Отчёты Trivy, 2026-12-05

- **IMPLEMENTED** — веб-страница Image Security с фильтром организации, покрытием и приоритетными находками. Проверена по HTTPS с реальным отчётом и учётной записью из другой организации. Регрессионный HTTP-тест закрепляет доступный фильтр и ответ 404 для чужой организации. [Сводка и приоритеты](../docs/security/trivy-image-import.md#сводка-и-приоритеты)

- **IMPLEMENTED** — импорт и чтение последнего отчёта для известного Docker-образа. Проверяются область доступа, неизменяемая идентичность и тип отчёта. Нормализованные находки и запись аудита сохраняются вместе.
- Сквозная HTTPS-проверка прошла с отчётом Trivy 0.64.1 для изолированного Docker-образа после двукратного применения миграции `016`. [Импорт отчёта](../docs/security/trivy-image-import.md)

- **IMPLEMENTED** — сводка покрытия Trivy и список приоритетных находок с ограничением по tenant и организации. Сводка по реальному отчёту совпала с сохранёнными данными через HTTPS. [Сводка и приоритеты](../docs/security/trivy-image-import.md#сводка-и-приоритеты)

## Защита Control Plane, 2026-12-05

- **IMPLEMENTED** — TLS и mTLS как условие production-старта, HSTS, точный список CORS, Secure-cookie, CSRF-защита, POST-выход и ограничение входа. Проверки проходят со свежей БД и включённым production-режимом. [Настройки Control Plane](../docs/security/PRODUCTION-SECURITY.md#настройки-control-plane)

- Устаревшие операции произвольного выполнения и синхронизации агента закрыты ответом `410`. Одобрение и удаление агента проверяют область доступа и создают аудиторскую запись в той же транзакции. История команд доступна в пределах текущей области агента. [REST API](../docs/api/control-plane-rest-api.md#история-команд-и-устаревшие-операции)
- **IMPLEMENTED** — выпуск API-ключа организации, хранение дайджеста и ограничение просмотра и отзыва по tenant. Миграция `015` сохраняет действующие ключи организаций и отзывает общий ключ из прежней начальной схемы. [Инструкция обновления](../go-deployment/README.md#upgrading-agent-api-key-storage)

- **IMPLEMENTED** — первичная настройка администратора. Свежая схема не задаёт пароль, повторный bootstrap отклоняется, а миграция `017` завершает сессии предустановленной учётной записи с неизменённым паролем. В изолированной БД проверены миграция и HTTPS-вход созданного администратора. [Первичная настройка](../go-deployment/README.md#creating-the-first-administrator)

## Граф активов, 2026-12-05

- **IMPLEMENTED** — граф агентских хостов, служб и установленных пакетов. Сохранение атомарно со снимком. UUID сохраняются при повторном обнаружении, а частичный отчёт сохраняет дату предыдущего наблюдения. [ADR-0004](decisions/ADR-0004-agent-asset-graph.md)
- Миграция `013` строит граф из актуальных снимков. Для REST проверяются tenant, организация и обе стороны связи. [Тестовые сценарии](../docs/development/TEST_PLAN.md)
- **IMPLEMENTED** — Docker-инвентарь Linux по локальному Unix-сокету. Изолированный контейнер и его образ прошли от реального движка Docker через собранный агент до HTTPS-графа после двукратного применения миграции `014`. [Настройка агента](../docs/agent/configuration.md#docker-inventory-on-linux)

## Инвентаризация агента, 2026-12-04

- **IMPLEMENTED** — последний снимок ОС, CPU и памяти. Проверены сохранение отчёта, REST-выдача, повторная доставка, отказ при несовпадении tenant, организации или сертификата и доступ после перевода агента в другую организацию. [Интеграционный тест](../control-plane-go/tests/integration/inventory_test.go)
- Собранный Linux-агент с отключённой телеметрией отправил снимок в Control Plane. Снимок прочитан через HTTPS после двукратного применения миграции `012` к прежней схеме PostgreSQL. [Обновление БД](../go-deployment/README.md#upgrading-agent-inventory)
- **IMPLEMENTED** — службы агента входят в снимок mTLS. JSON сохраняет различие между пустым результатом и отсутствием данных о службах. Существующие поля и RPC остались совместимыми при регенерации Go bindings. [Контракт gRPC](../control-plane-go/api/proto/agent.proto)
- Сквозная проверка с тестовым выводом `systemctl` прошла от собранного Linux-агента до HTTPS API. Агент также собран для Windows amd64. [План тестирования](../docs/development/TEST_PLAN.md)
- **IMPLEMENTED** — инвентарь установленных пакетов dpkg и RPM и системных приложений Windows. REST различает пустой результат и недоступный источник. Снимки по умолчанию сохраняются в той же таблице PostgreSQL. [Контракт REST](../docs/api/control-plane-rest-api.md#get-agentsidinventory)
- Проверено совпадение данных реального Debian-пакета в HTTPS-ответе с данными `dpkg-query`. Для RPM проверен разбор тестового вывода, для Windows — сборка агента amd64. [План тестирования](../docs/development/TEST_PLAN.md)
- **IMPLEMENTED** — локальные сетевые интерфейсы, MTU и IPv4/IPv6 в снимке. Проверены реальные имена интерфейсов Linux через HTTPS и сборка для Windows amd64.
- **PLANNED** — дополнительные провайдеры. [План развития](ROADMAP.md)

## Регистрация и heartbeat, 2026-12-04

- **IMPLEMENTED** — `Register` и `Heartbeat` проверяют организацию API-ключа и публичный ключ mTLS-сертификата. Проверены повторная регистрация с сохранением ID, одинаковые hostname в разных tenant, отказ при несовпадении tenant, организации или сертификата и отзыв API-ключа. [Интеграционный тест](../control-plane-go/tests/integration/enrollment_test.go)
- Миграция `011` добавляет привязку к публичному ключу. Старые агенты регистрируются заново со статусом `pending`. [Обновление БД](../go-deployment/README.md#upgrading-agent-enrollment)

## Журнал аудита, 2026-12-04

- **IMPLEMENTED** — запись и чтение событий агента на чистой схеме PostgreSQL. Интеграционный тест проверяет выдачу журнала своей организации, ограничения tenant и организации и лимит выдачи. [Go-тест](../control-plane-go/tests/integration/audit_test.go)
- **IMPLEMENTED** — миграция `010` согласует формат журнала. Проверено повторное применение на чистой, прежней и универсальной схемах, сохранение исходных UUID и данных исторических журналов. [Обновление БД](../go-deployment/README.md#обновление-журнала-аудита)
- В Linux на Go 1.26.0 прошли 25 Go-тестов и 12 HTTP-проверок. После переноса проверки причины TLS-отказа на серверную сторону набор mTLS прошёл 100 последовательных запусков. [План тестирования](../docs/development/TEST_PLAN.md)

## Тестирование на Windows 11, 2026-12-04

- На Node.js 24.20.0 прошли 12 из 12 HTTP-проверок Control Plane по HTTPS с одноразовой PostgreSQL. Покрыты cookie-сессия, списки, чтение ресурсов по ID и права `admin`, `operator`, `viewer`. [Руководство](../docs/development/TESTING_WINDOWS_JS.md)
- Полный Go-прогон Control Plane прошёл со свежей схемой на Go 1.27.4. Go-тесты БД и RBAC также прошли после двукратного применения миграции `009` к прежней схеме. Старые тестовые записи сохранились.
- Короткий Go-прогон Agent и все три случая mTLS в модуле Control Plane прошли. Сценарий Playwright в Edge прошёл вход, смену организации и выход. [План тестирования](../docs/development/TEST_PLAN.md)

## Phase 0 — Security Baseline (2026-11-27)

**Status:** IMPLEMENTED

### Critical Security Fixes

1. **Arbitrary command execution — BLOCKED**
   - File: `infra-agent-go/internal/executor/executor.go`
   - Change: Returns security error instead of executing commands
   - Status: IMPLEMENTED, tested on Windows and Linux
   
2. **Default API key — REMOVED**
   - File: `infra-agent-go/internal/commands/processor.go`
   - Change: Removed hardcoded fallback, requires explicit AGENT_API_KEY
   - Status: IMPLEMENTED, tested
   
3. **Command processor — DISABLED**
   - File: `infra-agent-go/internal/commands/processor.go`
   - Change: Polling loop disabled until typed operations ready
   - Status: IMPLEMENTED, shows security warning
   
4. **Agent registration — FIXED**
   - File: `control-plane-go/internal/api/grpc/server.go`
   - Change: Added organization_id to INSERT query
   - Status: IMPLEMENTED, agents register successfully

5. **Service sync — TEMPORARILY DISABLED**
   - File: `infra-agent-go/internal/discovery/discovery.go`
   - Change: Disabled until Control Plane endpoint fixed
   - Status: IMPLEMENTED, no errors in logs

6. **UI Services fix**
   - File: `control-plane-go/internal/api/rest/handlers_services.go`
   - Change: Return empty array instead of null
   - Status: IMPLEMENTED

### Testing Results

- **Windows Agent:** ✅ Verified (mTLS working, registration success, commands blocked)
- **Linux Agent:** ✅ Verified (remote server, mTLS working)
- **Command execution:** ✅ Blocked (confirmed via UI test)
- **Heartbeat:** ✅ Working (30s interval)
- **Service discovery:** ✅ Working (301 services on Windows)

### Documentation Created

- `.env.example` — secure configuration template
- `docs/SECURITY_AUDIT_PHASE0.md` — audit report
- `docs/SECRET_ROTATION_GUIDE.md` — rotation procedures
- `docs/SECURITY_BLOCKERS.md` — why features blocked
- `docs/PHASE0_COMPLETE.md` — final report
- `docs/LINUX_QUICK_START.md` — Linux testing guide
- Plus 5 additional checkpoint/testing docs

### Tests Added

- `infra-agent-go/internal/executor/executor_test.go`
- `infra-agent-go/internal/commands/processor_test.go`

### Next Steps

Phase 0.1 (optional hardening):
- TLS enforcement for PRODUCTION=true
- Cookie Secure flag dynamic
- CORS allowlist
- gRPC authz interceptor

Phase 1 (domain foundation):
- Typed operations registry
- Enrollment tokens
- Policy engine

## Исторический срез — аудит архива

**Snapshot:** 2026-11-27 archive review. Это инвентаризация кода и документации, не production certification.

| Area | Status | Note |
|---|---|---|
| Go Control Plane | PARTIAL | REST, gRPC, auth, DB, templates |
| Go Agent | PARTIAL | gRPC client, discovery, telemetry, command processor |
| PostgreSQL | PARTIAL | init SQL + migrations; canonical flow unresolved |
| Redis | UNKNOWN/PARTIAL | Compose/config exist; business usage not established |
| Login/session | PARTIAL | local login, bcrypt, DB sessions; hardening needed |
| Global/org RBAC | PARTIAL | role checks exist; audit all routes |
| Multi-tenancy | PARTIAL | tenant fields/filters; gRPC enrollment has default tenant issue |
| Agent registration | PARTIAL | gRPC registration exists; secure identity binding incomplete |
| Heartbeat | PARTIAL | gRPC heartbeat updates last heartbeat |
| Inventory | PARTIAL | discovery exists; gRPC ReportInventory storage TODO |
| OTEL/metrics | PARTIAL | packages/config exist; end-to-end validation needed |
| Web UI | PARTIAL | server templates and agent/settings screens |
| Command execution | BLOCKED | arbitrary shell path unsafe |
| TLS/mTLS | PARTIAL | TLS code exists; flags/defaults and identity binding need hardening |
| Audit | PARTIAL | schema and some calls exist; coverage/integrity incomplete |
| Docker inventory | PLANNED | complete UnifiedOps inventory not confirmed |
| Trivy/SBOM/CVE | PLANNED | integrated product module not confirmed |
| Patch management | PLANNED | workflow not confirmed |
| OpenBao/Passbolt | PLANNED | integration not confirmed |
| Emergency access | PLANNED | implementation not confirmed |
| Wazuh/Zabbix providers | PLANNED | provider registry not confirmed |
| Service Desk | PLANNED/PARTIAL | service management exists; full ticket workflow not confirmed |
| Owner Dashboard | PLANNED | management UX not confirmed |
| AI Operations | PLANNED | safe tool/policy architecture not confirmed |

### Технический долг на дату аудита
Arbitrary shell execution; default agent key; legacy REST client security; gRPC identity/tenant binding; TLS defaults; cookie flags; wildcard CORS; inline Compose credentials; mutable image tags; migration duplication; incomplete audit/security tests; documentation drift.

### Этапы, сформулированные на дату аудита
0. Security & Repository Baseline.
1. Domain Foundation.
2. Inventory & Docker.
3. Security Analyzer.
4. Secrets & Recovery.
5. Automation & Verification.
6. Service Desk & role-specific UX.
7. AI Assistant.

A status becomes IMPLEMENTED only after code exists, tests cover positive and negative cases, tests actually pass, and docs are updated.
