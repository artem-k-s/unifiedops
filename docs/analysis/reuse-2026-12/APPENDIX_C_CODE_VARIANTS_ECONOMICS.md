# Приложение C — Карта кода, варианты, сценарии, экономика, E0 и backlog

- к отчёту `UNIFIEDOPS_REUSE_ANALYSIS_2026-12-25.md` (ревизия 2)
- baseline: `docs/strategy-2027` @ `e8c082b` (2026-12-25)
- все числовые оценки — `PROPOSED`, если не указано иное

## C.1 Карта существующего кода и классы решений

Объём: `control-plane-go` ≈382 КБ Go без сгенерированного кода и тестов; `infra-agent-go` ≈152 КБ; 36 шаблонов ≈170 КБ; 26 миграций; 4 CI workflow; ≈13–15 тыс. LOC без генерации.

| Подсистема | Файлы (ориентиры) | Класс | Аргументация |
|---|---|---|---|
| Организации, членство, tenant-scope | `internal/database/organizations.go`, `users.go`, `read_access.go` | **KEEP** | уникальная ценность; замена = переписывание модели доступа |
| Аутентификация, сессии | `internal/auth/*`, `handlers_web.go`, `login_limit.go` | **ADAPT** | OIDC через `coreos/go-oidc` + Keycloak; break-glass остаётся |
| RBAC (3 роли + org-роли, 3 слоя) | `auth/middleware.go`, `database/users.go`, SQL-предикаты | **ADAPT** | `Casbin` вместо самописных правил |
| Аудит: события и маппер | `internal/audit/event.go`, `metadata.go`, `persistence.go` | **KEEP** | закрытая модель, есть тесты; 027 создал append-only схему |
| Аудит: писатель и read API | отсутствуют (проверено grep) | **BUILD (минимальный)** | без писателя схема не работает |
| Реестр активов, связи | `database/assets.go`, `asset_catalog.go`, `asset_detail.go` | **KEEP / BUILD (тонкий)** | ADR-0010 |
| Идентичность агента | `api/grpc/enrollment.go`, `migrations/026` | **KEEP**; дефект ротации → **ADAPT** | сильная модель, нет ротации (SEC-04) |
| Ingest инвентаря | `api/grpc/inventory.go`, `database/inventory.go`, 012–014 | **KEEP** | атомарный идемпотентный, проверен аудитом |
| Коллекторы агента | `infra-agent-go/internal/discovery/*` (26 файлов) | **FREEZE** | функция уходит к osquery/Zabbix/MeshCentral после подтверждения |
| Типизированные операции | `internal/executor/*`, `database/service_restart.go` | **ADAPT** | подписанные тикеты сохранить, канал доставки — BUILD |
| Мёртвый командный слой | `infra-agent-go/internal/commands/*` | **REMOVE LATER** | не подключён к бинарнику |
| Импорт Trivy | `internal/security/*`, `database/trivy*` | **KEEP (нормализация)** | сопоставление с инвентарём — ценность продукта |
| Отчёт о парке | `database/fleet_report.go` | **KEEP** | рендер — ECharts/Gotenberg |
| Квитанция бэкапа | `internal/backup/receipt.go` | **REPLACE** | статусы из Restic/Kopia/PBS по API |
| Телеметрия | `internal/telemetry/*`, agent `internal/telemetry` | **KEEP** | OTel SDK используется |
| Миграции | 26 SQL | **REPLACE (runner)** | SQL сохраняем, раннер — Goose; 008 переписать |
| UI-шаблоны | 36 файлов ≈170 КБ | **KEEP** | каркас остаётся; CDN → локально; HTMX |
| Статика | `static/css`, `static/js` | **ADAPT** | локальные Bootstrap/ECharts |
| CI/release | `.github/workflows/*`, `scripts/release/*` | **KEEP** | + Syft/Cosign/OSV-Scanner |
| Мониторинг в поставке | `docker-compose.monitoring.yml` | **REMOVE LATER** | AGPL-риск, Jaeger v1 EOL |

## C.2 Варианты A–E

Сводная таблица — в основном отчёте (§15); здесь только аргументация отказов. **Не B:** 40–70 ИИ-дней миграции, второй стек (Python + MariaDB + Redis), потеря текущей модели доверия агентов, GPL-3.0 у ERPNext — ради экранов, которые уже есть. **Не C в чистом виде:** без своего ядра аудит и изоляция становятся набором API-вызовов; по новой разработке C и E равны (8–14 ИИ-дней), но у C больше точек отказа на API-ключах и больше контрактных тестов. **Не D в чистом виде:** декларация не создаёт решений и аудита; слой инвариантов нужен, но ядро не заменяет.

## C.3 Сценарии

### Сценарий 1: Zabbix → инцидент → GLPI → MeshCentral → Ansible → проверка → аудит → документация

| Шаг | Исполнитель | Аудит | Свой код |
|---|---|---|---|
| 1. Problem | Zabbix | — | адаптер problems |
| 2. Сопоставление актива | UnifiedOps | `asset.matched` | реконсиляция |
| 3. Инцидент | UnifiedOps | `incident.created` | модель + политика |
| 4. Тикет | GLPI API | `ticket.linked` | адаптер GLPI |
| 5. Сессия | MeshCentral API/WS | `session.opened` | адаптер + TTL-ссылка |
| 6. Операция | Ansible/AWX (фиксированный job template, allow-list) | `action.requested` | approval + запуск |
| 7. Проверка | UnifiedOps + Zabbix | `action.verified` | правило проверки |
| 8. Документация | MkDocs-генератор | `doc.updated` | шаблон |

### Сценарий 2: Новое устройство → агенты → инвентарь → мониторинг → бэкап → документация

| Шаг | Исполнитель | Свой код |
|---|---|---|
| 1. Регистрация | UnifiedOps (ключ организации, SPKI) | да (KEEP) |
| 2. Установка агентов | Ansible / MeshCentral / пакетные менеджеры | политика, оркестрация |
| 3. Инвентарь | osquery/Fleet, Zabbix, агент (FREEZE) | нормализация, дедупликация |
| 4. Мониторинг | Zabbix/VM | алертинг не свой |
| 5. Бэкап | Restic/Kopia по политике | политика + проверка статуса |
| 6. Документация | генератор из реестра | шаблон + источники |

### Сценарий 3: Wazuh/Trivy → угроза → актив → инцидент → ИИ → approval → операция → аудит

| Шаг | Исполнитель | Ограничение |
|---|---|---|
| 1. Событие/находка | Wazuh / Trivy | — |
| 2. Сопоставление актива | UnifiedOps | confidence, конфликты в ручную очередь |
| 3. Инцидент | UnifiedOps | идемпотентность по естественному ключу |
| 4. ИИ-анализ | LiteLLM → модель | read-only, только подтверждённые данные, источники обязательны |
| 5. Согласование | UnifiedOps approval | MFA для опасных действий |
| 6. Операция | типизированная операция / Ansible | allow-list, TTL, подпись |
| 7. Аудит | UnifiedOps | append-only + хеш-цепочка |

### Сценарий 4: Замена Service Desk
Контракт `CreateTicket/UpdateTicket/LinkObject/ListTickets` + контрактные тесты на двух продуктах + `provider_route`. Проверяется в E0-1.

### Сценарий 5: Отказ общего сервиса
PostgreSQL недоступна → ядро отвечает 503 «данные недоступны» (не «норма»). Keycloak недоступен → активные сессии живут, break-glass админ, новые входы недоступны. Прокси недоступен → UI/API недоступны; поведение агентов — **гипотеза** (`VERIFY`, E0-3). Аварийный контур не зависит ни от чего перечисленного.

### Сценарий 6: Обновление с изменением API
Capability probe → контрактные тесты против закреплённой версии → при несовместимости явная ошибка и отказ от обновления → один пакет = один PR = один откат.

## C.4 Экономика

### C.4.1 База (ROADMAP_V2) и рекомендуемая — накопительно, ИИ-дни

| Этап | База | Рекомендуемая | Δ | Что экономится |
|---|---|---|---|---|
| Документация | 3–4 | 3–4 | 0 | — |
| M0 — E0 | 8–12 | 8–12 | 0 | проверки те же + лицензионный гейт |
| M1 | 16–22 | 13–18 | −3…−4 | библиотеки вместо своих подсистем |
| M2 — V1 | 26–36 | 20–28 | −6…−8 | нет своего UI-фреймворка, движка, мигратора, очереди |
| M2.5 | 36–50 | 27–39 | −9…−11 | генерация коннекторов, готовые отчёты |
| M3 | 44–62 | 33–48 | −11…−14 | меньше своих подсистем = меньше багов и полировки |

Итого к M3 ≈−17…−25 %.

### C.4.2 Абсолютная стоимость избегаемой работы

| Блок | ИИ-дни (`PROPOSED`) |
|---|---|
| Генерация клиентов (`oapi-codegen`) | 10–15 |
| БД-слой (`sqlc`, `Goose`) | 6–10 |
| Права и вход (`Casbin`, `go-oidc`) | 8–11 |
| Очередь (`River`) | 4–7 |
| Секреты/PKI (`OpenBao`, `step-ca`) | 8–12 |
| UI и отчёты (`HTMX`, `ECharts`, `Gotenberg`, `Caddy`) | 10–14 |
| Наблюдаемость и тесты (`OTel`, `Testcontainers`) | 3–5 |
| **Итого** | **49–74** |
| Отдельно: собственный движок (не нужен на V1) | 4–7 (V1), 10–16 (фаза 2) |

Эта сумма **не равна** дельте дорожной карты: база уже построена по Reuse First и эту работу не предусматривала; часть выигрыша уходит на интеграцию, контрактные тесты и лицензионный слой.

### C.4.3 Часы владельца

| Этап | База | Рекомендуемая | Комментарий |
|---|---|---|---|
| До V1 | 32–48 | 26–38 | решения о лицензиях заменяют решения о разработке |
| До пилота | 46–68 | 38–54 | + приёмка контрактных тестов |
| До M3 | 66–98 | 54–78 | юридическая проверка поставки |

### C.4.4 TCO (`PROPOSED`, параметры владельца)

| Устройств | Процессов | vCPU / RAM | Инфраструктура, $/мес | Сопровождение, ч/мес |
|---|---|---|---|---|
| 10 | 2–3 | 2 / 4 ГБ | 20–40 | 2–4 |
| 100 | 4–6 | 4 / 8–12 ГБ | 60–120 | 4–6 |
| 300 | 6–8 | 8 / 16–24 ГБ | 120–250 | 6–10 |
| 1000 | 8–10 | 16 / 32–48 ГБ | 250–500 | 10–16 |

`TCO(1 год) = 12 × (инфраструктура + часы × ставка)`;
`TCO(3 года) = 3 × TCO(1 год) + амортизация разработки`; пример при ставке 20 $/ч — в основном отчёте §17 и `ARCHITECTURE_BASELINE.md` §11 (`ESTIMATED`).
Сравнение: E против «всё своё» — −17…−25 % разработки и −1…−2 ч/мес; E против B — −40…−60 % сопровождения и −30…−50 % инфраструктуры.

### C.4.5 Чувствительность

| Фактор | Влияние |
|---|---|
| Владельцу нужен визуальный редактор сценариев для клиентов | +12–20 ИИ-дней, +1 JVM-процесс (Kestra) |
| HA требуется раньше | +10–15 ИИ-дней, +2–3 процесса |
| osquery/Fleet не заменяет коллекторы | 0 экономии по инвентарю, FREEZE продлевается |
| Много организаций на инстанции | отдельные Zabbix/Wazuh → +ресурсы |
| EE-функции Kestra нужны сразу | +коммерческая лицензия или свои RBAC-обёртки |

## C.5 E0: дельта-набор

| # | Проверка | Критерий приёмки | Тип |
|---|---|---|---|
| E0-1 | GLPI + альтернатива (iTop/Zammad) | тикет+связь с активом на обоих; переключение `provider_route` без кода | усиление |
| E0-2 | Keycloak: OIDC + MFA + realm-per-org + break-glass | вход, MFA, смена IdP без изменения RBAC | усиление |
| E0-3 | Caddy как единый edge | TLS, WSS MeshCentral, OIDC redirect, offline-CA | новое |
| E0-4 | River на PostgreSQL | транзакционная постановка, unique jobs, retry, восстановление | новое |
| E0-5 | OpenBao/step-ca offline | выдача/ротация без внешней сети, восстановление ключей | новое |
| E0-6 | Лицензионный гейт | ScanCode + SPDX-реестр блокирует SA/NC в поставке | новое |
| E0-7 | Zabbix 8.x | problems/maintenance/пагинация/деградация | перенос |
| E0-8 | Исключить проверку движков до фазы 2 | — | сокращение |

Итого: 4 новых, 3 усиления/переноса, 1 сокращение.

## C.6 Реестр ключевых утверждений

| Утверждение | Статус | Источник |
|---|---|---|
| Directus: MSCL-1.0-GPL (запрет Competing Use) | CONFIRMED | `raw …/directus/main/license` |
| n8n: Sustainable Use v1.0 | CONFIRMED | `raw …/n8n/HEAD/LICENSE.md` |
| Windmill: AGPLv3 + проприетарный CE/EE | CONFIRMED | `raw …/windmill/HEAD/LICENSE`, README |
| Kestra: Apache-2.0 ядро, RBAC/policies — EE | CONFIRMED | `raw …/kestra/develop/README.md` |
| Temporal: MIT; River: MPL-2.0 | CONFIRMED | `api.github.com/repos/*` |
| Frappe: MIT; ERPNext: GPL-3.0 | CONFIRMED | `api.github.com/repos/frappe/*` |
| ToolJet: AGPL-3.0; Appsmith: Apache-2.0 + `ee/` | CONFIRMED | `api.github.com/repos/*` |
| NetBox: Apache-2.0 + официальный `go-netbox` | CONFIRMED | `api.github.com/repos/netbox-community/*` |
| HTMX: 0BSD; Goose: MIT; Testcontainers: MIT | CONFIRMED | `raw …/LICENSE` |
| Trivy 0.77.0 (2026-12-01) | CONFIRMED | `releases.atom` |
| Kestra v2.1.2 (12-22); Windmill v1.920.0 (12-25); n8n 3.7.6 (12-24); Activepieces 0.95.0 (12-14); Node-RED 5.0.12 (12-18) | CONFIRMED | `releases.atom` |
| StackStorm 3.9.0 (2026-01-12) | CONFIRMED | `releases.atom` |
| Grafana Go-клиент: Apache-2.0 (не AGPL) | VERIFY | `api.github.com/repos/grafana/grafana-openapi-client-go` |
| Benthos/Redpanda Connect: лицензия не подтверждена | UNVERIFIED | LICENSE 404, GitHub license = null |
| Karavan: репозиторий не найден (404) | UNVERIFIED | `api.github.com/repos/apache/camel-karavan` |
| AWX: Apache-2.0 при SPDX NOASSERTION | VERIFY | GitHub + LICENSE |
| В `internal/audit` нет писателя; в handlers нет вызовов аудита | CONFIRMED (код) | grep по репозиторию |
| UI использует внешние CDN (Bootstrap 5.3.0, Alpine 3.x) | CONFIRMED | `templates/layout/base.html`, `login.html` |
| 6 дефектов безопасности OPEN | CONFIRMED | `docs/SECURITY_BLOCKERS.md` |
