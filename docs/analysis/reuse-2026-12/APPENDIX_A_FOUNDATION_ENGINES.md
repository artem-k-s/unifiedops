# Приложение A — Готовые платформы, движки интеграции, декларативная композиция

- к отчёту `UNIFIEDOPS_REUSE_ANALYSIS_2026-12-25.md`
- все проверки 2026-12-25; источники — `SOURCES.csv`
- статусы: `CONFIRMED` (получено официальным запросом), `VERIFY` (официальная документация/структура, страница не открывалась), `PROPOSED` (оценка), `UNVERIFIED` (нет данных)

## A.1 Готовые прикладные платформы (Tier-1, 18 кандидатов)

| Платформа | Класс | Лицензия (SPDX + редакция) | Self-host без K8s | Стек / БД | Мультитенантность | RBAC | Вердикт | Лицензия/метаданные |
|---|---|---|---|---|---|---|---|---|
| Backstage | IDP-портал | Apache-2.0 (без EE ядра) | да (Node + PG) | TS/React, Node 20/22, PG | нет (один инстанс = одна орг.) | permission framework в коде | резерв (идея каталога) | CONFIRMED |
| Frappe Framework | low-code фреймворк | MIT (весь репозиторий) | да (bench + nginx) | Python 3.10+, MariaDB/PG, Redis, Gunicorn | **да, multi-site** (сайт = отдельная БД) | роли + DocPerm + User Permission (row-level) | **Tier-2** | CONFIRMED |
| ERPNext | ERP-слой на Frappe | GPL-3.0 | да | Python, MariaDB/PG, Redis | как Frappe | как Frappe | Tier-2 при приемлемости GPL | CONFIRMED |
| Directus | data platform / CMS | **MSCL-1.0-GPL** (source-available: запрет Competing Use, защита license-key) | да | Node, PG/MySQL/SQLite, Redis опц. | нет | роли + permissions + правила | **ОТКЛОНЁН (лицензия)** | CONFIRMED |
| Appsmith | no-code internal tools | Apache-2.0 (корень), `ee/` — коммерческая | да (compose) | Java Spring + React, MongoDB, Redis | нет (workspaces) | роли workspace, granular — EE | Tier-2 как UI-слой | CONFIRMED |
| ToolJet | no-code + workflows | AGPL-3.0 | да (compose) | Node/NestJS, React, PG, Redis опц. | нет (workspaces) | granular RBAC, часть в EE | резерв | CONFIRMED |
| Budibase | low-code + automations | GPLv3 (`packages/pro` — BSL, генератор — MPL-2.0) | да | Node/TS, CouchDB, PG/MySQL как источники | нет | роли + per-table/row | резерв | CONFIRMED |
| NocoBase | no-code metadata-платформа | AGPL-3.0 ядро + коммерческие плагины | да (compose/CLI) | Node/TS, PG/MySQL/SQLite, Redis опц. | «multi-app»; организации — коммерческий плагин | роли + field-level права | **Tier-2** | CONFIRMED |
| Refine | React meta-фреймворк | MIT | библиотека | TS/React, бэкенд любой | н/д | через ваш бэкенд | резерв как UI | CONFIRMED |
| Strapi | headless CMS | MIT Expat CE, `ee/` отдельно | да | TS/Node, PG/MySQL/SQLite | нет | роли + permissions (granular/SSO — EE) | отклонён (CMS-модель) | CONFIRMED |
| Baserow | no-code БД | MIT Expat OSE, `premium/`/`enterprise/` проприетарные | да | Django/Python, PG, Redis, Celery | нет | роли workspace/таблицы | резерв | CONFIRMED |
| iTop | ITSM + CMDB | AGPL-3.0 | да (LAMP) | PHP, MySQL/MariaDB | Organizations как scoping | профили + scopes | Tier-2 как референс CMDB | CONFIRMED |
| GLPI | ITSM/CMDB/ITAM | GPL-3.0 | да (LAMP) | PHP ≥8.3, MariaDB ≥10.11/MySQL ≥8 | **Entity Separation** | профили + права | Tier-2 как сервис | CONFIRMED |
| Odoo | ERP-фреймворк | LGPL-3.0 Community; EE проприетарная | да | Python, PG | multi-DB (db-per-tenant) | группы + record rules | отклонён (ERP-центричность) | CONFIRMED |
| Twenty | CRM-платформа | AGPL-3.0 | да (compose) | TS/NestJS, PG, Redis, BullMQ | workspaces | базовые роли | отклонён (домен/зрелость) | VERIFY |
| Payload | CMS/app-фреймворк | MIT | да | TS/Next.js, PG/Mongo/SQLite | нет нативно | access control функциями | резерв | CONFIRMED |
| Metabase | BI | AGPL-3.0 OSE + коммерческая | да | JVM 21, PG/MySQL | нет | группы + permissions | отклонён (BI) | VERIFY |
| NocoDB | no-code поверх внешней БД | AGPL-3.0 | да | Node/TS, PG/MySQL/SQLite | нет (bases) | роли base/table | резерв | VERIFY |

> Статус в этой таблице относится к **лицензии и метаданным репозитория**. Свойства продукта (мультитенантность, RBAC, workflow, аудит, эксплуатация) получены из README/официальной документации и имеют статус `VERIFY`, если в строке не указано иное.

### A.1.1 Пригодность как основы ядра (кратко)

Frappe: DocType + Link/Table/Dynamic Link, **Workflow DocType**, Version-история (не immutable), Python/JS apps через hooks, OAuth/social, S3-бэкапы; **не покрывает** mTLS/SPKI агентов — ближайший к «заменить ядро» (40–70 ИИ-дней). NocoBase: коллекции + связи, **workflow-движок**, audit log (immutable — VERIFY), JS/TS microkernel, SSO-плагин (часть коммерческая), нужен npm-зеркало в air-gap. GLPI/iTop: ITIL-процессы, approvals, impact-связи, PHP-плагины/XML-модель — остаются провайдерами. Backstage: каталог Component/System/API + Scaffolder (не BPM), аудита нет — только идея.

### A.1.2 Tier-2 платформы: стоимость (PROPOSED, ИИ-дни)

Интеграция / миграция с Go-ядра: Frappe 25–45 / 40–70; NocoBase 30–50 / 45–80; Appsmith 10–18 / 0–5 (ядро остаётся); GLPI 15–30 / 30–60; iTop 20–35 / 40–70. Остаётся своим во всех случаях: ingest инвентаря, mTLS/SPKI, append-only аудит, миграции, композиция. Условия отказа: Frappe — если append-only аудит и mTLS нельзя вынести без потери SLA; NocoBase — если нужен offline-апгрейд без npm-зеркала; GLPI — если нужна изоляция БД на организацию; iTop — если нужен современный API-контракт; Appsmith — если нужен air-gap без Docker Hub и полный RBAC бесплатно.

## A.2 Движки интеграции, оркестрации и событий (Tier-1, 21 кандидат)

Классы: API Integration · API Gateway · Event Processing · Data Transformation · Workflow Orchestration · Infrastructure Automation · Durable Execution · Connector Framework · Visual Builder. Продукты разных классов не сравниваются как взаимозаменяемые.

| Продукт | Класс | Лицензия | Без K8s | Зависимости / SIS | Коннекторы | Вердикт |
|---|---|---|---|---|---|---|
| **River** | Durable Execution (библиотека) | MPL-2.0 | да (in-process) | PostgreSQL ✓ | — | **ИСПОЛЬЗОВАТЬ на V1** |
| Kestra | Workflow Orchestration / Event | Apache-2.0 (ядро; RBAC/policies — EE) | да (local/docker/VM) | PG/MySQL ✓, Kafka/Redis только триггеры | «сотни плагинов» (заявл.) | **кандидат фазы 2** |
| Temporal | Durable Execution | MIT | да | Cassandra/PG/MySQL, ES опц. | нет коннекторов, только SDK | резерв (HA, длинные воркфлоу) |
| Activepieces | Visual Builder (AI/MCP) | MIT (вне `packages/ee`) | да | PG + Redis | 280+ pieces, MCP | резерв (AI/MCP-слой, 0.x) |
| Windmill | Durable Execution / code-first | AGPLv3 + проприетарный CE/EE | да | только PG ✓ | Hub resources | **отклонён** (нужна коммерческая лицензия для поставки) |
| n8n | Visual Builder / API Integration | **Sustainable Use v1.0** + `.ee` | да | PG + Redis | 400+ (заявл.) | **отклонён** (поставка клиенту запрещена) |
| Node-RED | Visual Builder / Event | Apache-2.0 | да | БД нет | палитры узлов | отклонён (нет RBAC/тенантов; function = произвольный код) |
| StackStorm | Infra Automation / Event | Apache-2.0 | да (4 сервиса) | **MongoDB + RabbitMQ + Redis** — вне SIS | 160 packs / 6000 actions (заявл.) | отклонён (зависимости, ~год без релиза) |
| Apache Camel | Integration framework (библиотека) | Apache-2.0 | да (в JVM-сервисе) | JVM, брокер опц. | 350+ (заявл.) | отклонён (нет RBAC/аудита/durable) |
| Karavan | Visual designer | **UNVERIFIED** (репозиторий 404) | да | нужен Camel-runtime | через Camel | отклонён (не движок; не подтверждён) |
| Camel K | Integration на K8s | Apache-2.0 | **нет** | Kubernetes | — | отклонён по условию |
| Benthos / Redpanda Connect | Data Transformation | **UNVERIFIED** (LICENSE 404, GitHub license = null) | да (Go-бинарь) | нет | ~200+ (заявл.) | отклонён до подтверждения лицензии |
| Apache NiFi | Data Transformation | Apache-2.0 | да | JVM + внутренние репозитории | 300+ processors (заявл.) | отклонён (не про инциденты, тяжёлый) |
| Apache Airflow | Batch orchestration | Apache-2.0 | да | PG + Redis/Celery | providers (~1000 заявл.) | отклонён (batch, Python-DAG = произвольный код) |
| Nango | Connector Framework | **Elastic License 2.0** | да (урезанный набор) | PG + Redis | 1800+ API (заявл.) | отклонён (ELv2, SaaS-OAuth) |
| Argo Workflows | Orchestration на K8s | Apache-2.0 | **нет** | Kubernetes | нет | отклонён по условию |
| Argo Events | Event на K8s | Apache-2.0 | **нет** | Kubernetes | сенсоры | отклонён по условию |
| Rundeck | Infra Automation / runbook | Apache-2.0 (+ Enterprise) | да | H2 или PG/MySQL | плагины SSH/WinRM/Ansible | резерв (исполняет команды на хостах — нарушает запрет) |
| Asynq | Очередь (библиотека) | MIT | да | Valkey/Redis | — | резерв (нужен Redis) |
| NATS JetStream | Брокер | Apache-2.0 (VERIFY) | да (сервис) | нет в SIS | — | отклонён (новый компонент) |
| gocron / robfig-cron | Планировщик (библиотека) | MIT | да | нет | — | использовать как вспомогательный (`gocron`) |

### A.2.1 Матрица свойств (движки, допущенные к сравнению)

| Свойство | Kestra | Temporal | Windmill | Activepieces | n8n | River |
|---|---|---|---|---|---|---|
| Durable после рестарта | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ (PG) |
| Повторы/таймауты | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| Согласование человеком | ✓ | ✓ (signal) | ✓ (`waitForApproval`) | ✓ | ✓ | своё |
| Git/версионирование | ✓ встроенный Git | код в Git | ✓ | ✓ | export/import | код в Git |
| OpenAPI/клиент | API + SDK (Py/JS/Terraform) | gRPC | OpenAPI + клиенты (Py/TS/Go/PS) | SDK TS | REST | Go |
| Go-встраиваемость | нет | **да (SDK, воркеры)** | клиент | нет | нет | **да** |
| OIDC/RBAC | SSO/RBAC — EE | authorizer/JWT (нет RBAC) | SSO/роли | SSO — EE | SSO — платно | нет (своё) |
| Изоляция организаций | namespaces | namespaces | workspaces/folders | projects | проекты только в платных | своя |
| Произвольное исполнение | только при разрешённых плагинах | нет по дизайну | **да** (скрипты, nsjail) | да (code + HTTP) | да | **нет** |
| Ресурсы | JVM 1–2 ГБ+ | 2–4 ГБ+ | 1–2 ГБ/воркер | ~1 ГБ/воркер | 0,5–1 ГБ+ | ~50 МБ |
| Обновление | мажоры 2.x | schema-миграции | ежедневные 1.x | 0.x breaking | частые мажоры | semver |
| Заменяемость | средняя | средняя | низкая | средняя | низкая | высокая |

### A.2.2 Tier-2 движки: что остаётся своим

| Движок | Интеграция, ИИ-дни | Что всё равно делаем сами | Лицензионные обязанности |
|---|---|---|---|
| Kestra | 12–20 (+4–8 мост) | модель, аудит, RBAC-мост, white-list операций | Apache-2.0: NOTICE, отметка изменений; EE не включать |
| Temporal | 10–18 (+6–10) | все коннекторы и модель | MIT: copyright/license |
| Windmill | 10–16 (+6–10) | модель, аудит, RBAC-мост, sandbox-политика | AGPL или коммерческая лицензия |
| Activepieces | 8–14 (+4–8) | модель, аудит, pieces под SIS (TS) | MIT; packages/ee не включать |
| n8n | 8–15 (неприменимо) | модель, аудит, RBAC | поставка запрещена |

## A.3 Декларативная композиция

| Инструмент | Что реально описывает | K8s | Лицензия | Вердикт |
|---|---|---|---|---|
| Docker Compose | состав, образы/теги (версии), env, volumes, healthcheck, `profiles`, depends_on | нет | Apache-2.0 | **используем** (runtime) |
| Ansible | установка/обновление/бэкап/восстановление/откат, инвентарь, идемпотентные модули | нет | GPL-3.0 | **используем** (lifecycle) |
| CUE | типизированные контракты: схема компонента, версии, допустимые комбинации, генерация Compose/env, проверка совместимости | нет | Apache-2.0 | **рекомендуется** (build-time) |
| Jsonnet | генерация/шаблонизация без инвариантов | нет | Apache-2.0 | резерв |
| OpenTofu | инфраструктура (VM/сеть/диски) | нет | MPL-2.0 | резерв (bare-metal профиль) |
| Dagger | пайплайны проверок в коде, контейнерные шаги, кэш | нет | Apache-2.0 | резерв (контрактные тесты) |
| Backstage catalog | каталог компонентов + шаблоны | нет | Apache-2.0 | берём идею, не рантайм |
| Helm | пакеты k8s | **да** | Apache-2.0 | отклонён |
| Kustomize | оверлеи k8s | **да** | Apache-2.0 | отклонён |
| Crossplane | композиции ресурсов + reconciliation | **да** | Apache-2.0 | отклонён (концепция Composition — в дизайн) |
| ArgoCD / Flux | GitOps-синхронизация кластера | **да** | Apache-2.0 | отклонён (GitOps-принцип — берём) |

### A.3.1 Пробел Compose+Ansible

Нет только проверок инвариантов «версия ↔ версия ↔ лицензия ↔ профиль» и контрактов API. Оценка своего кода без CUE — 22–36 ИИ-дней (детали в §6 отчёта).

## A.4 Методологии композиции

| Методология | Суть | Носители | Что берём | Чего не хватает |
|---|---|---|---|---|
| Composable Architecture | заменяемые части с явными контрактами | CUE, OpenAPI, Compose, Dagger | контракты API/данных | политик лицензий и tenant-модели |
| CBSE | повторное использование компонентов с интерфейсами | OpenAPI, protobuf/gRPC | mTLS/gRPC как готовый контракт | жизненного цикла поставки |
| Capability-based Architecture | продукт описан через возможности | capability map, Backstage catalog | «возможность → компонент → версия → лицензия» | готового формата |
| Software Product Lines | линейка из общих активов + вариативность | feature-модели, Ansible | feature-модель профилей | runtime-композиции |
| Software Factory | конвейер сборки из заготовок | Backstage templates, Dagger | шаблоны адаптеров/профилей | доменной модели |
| Platform Engineering | платформа как продукт | Backstage, Crossplane | SIS + self-service | изоляции клиентов |
| IDP | портал self-service | Backstage | каталог + шаблоны | прикладных объектов |
| GitOps | Git — источник истины | ArgoCD/Flux, Dagger | Git как источник состава | reconciliation без K8s |
| Low-code/No-code | приложение из конфигурации | Frappe, NocoBase, Appsmith | метаданные-объекты и формы | аудита и модели доверия |
| Declarative Product Composition | продукт целиком декларацией | CUE, Compose, feature-модели | один манифест → профили + проверки | готовой реализации |
| AI-assisted Product Composition | ИИ подбирает компоненты и генерирует конфиги | LLM + CUE/OpenAPI + лицензионный реестр | ускорение отбора и генерации | гарантий корректности |

Якорные источники: CNCF Platforms White Paper, OpenGitOps Principles v1.0, SEI Software Product Lines, «Software Architecture in Practice» (composability). Статус `VERIFY` (литература, страницы не открывались из-за лимита).
