# Приложение B — Коннекторы, SDK и готовые библиотеки

- к отчёту `UNIFIEDOPS_REUSE_ANALYSIS_2026-12-25.md`
- проверки 2026-12-25; источники — `SOURCES.csv`; статусы `CONFIRMED` / `VERIFY` / `UNVERIFIED`
- ограничение: анонимный лимит `api.github.com` (403 после ~12 запросов) — часть строк `VERIFY`

## B.1 Коннекторы и SDK к целевым продуктам

| Продукт | Официальный клиент | Сторонний Go-клиент | Версии API | Авторизация | Изоляция организаций | Ключевые операции | Генерация из спеки | Что пишем сами | Статус |
|---|---|---|---|---|---|---|---|---|---|
| MeshCentral | нет SDK; REST v1 + WS API | community (Node) | REST/WS | локальные аккаунты + 2FA; API-ключи — VERIFY | частично (mesh/группы) | устройства, exec, desktop, файлы | нет спеки | WS-клиент, mesh→org маппинг | CONFIRMED (API — VERIFY) |
| Zabbix | нет SDK; JSON-RPC | `go-zabbix-api` (community) | JSON-RPC 6.0/7.x | API-токен (5.4+) или user+session | нет (host groups) | host.get, item.get, problem.get, event.acknowledge | нет (JSON-RPC) | обёртка токенов, нормализация | CONFIRMED |
| GLPI | нет SDK; REST v1 (+v2 в 11/12) | community PHP | REST v1; v2 — VERIFY | App-Token + Session-Token; OAuth2 (v2) — VERIFY | **да (entities)** | тикеты, активы, пользователи | v2 OpenAPI — VERIFY | маппинг entities↔org, поля ITIL | CONFIRMED |
| iTop | нет SDK; REST | community PHP | REST v1 | user/pass, token; OAuth — VERIFY | **да (Organisations)** | тикеты, CI/CMDB, связи | Swagger в поставке — VERIFY | схема классов, OQL | CONFIRMED |
| NetBox | `pynetbox` (Py); **`go-netbox` (Go, официальный)** | — | REST v2 | API-токен (v2 tokens в 4.5+) | частично (tenants) | devices, IP, sites, VLAN, virtualization | **OpenAPI 3 — да** | совместимость версий клиента, пагинация | CONFIRMED |
| Zammad | нет SDK; REST | нет | REST v1 | токен, Basic, OAuth2/OIDC | частично (organizations/groups) | тикеты, статьи, пользователи | OpenAPI в репо — VERIFY | маппинг org/групп, состояния | CONFIRMED |
| Wazuh | нет SDK; REST (JWT) | community | Wazuh API 4.x | JWT (basic → token) | нет (RBAC без мультитенантности) | агенты, syscheck, alerts, active-response | OpenAPI — VERIFY | склейка индексов, энроллмент | CONFIRMED |
| Trivy | **официальная Go-библиотека + CLI + server (Twirp)** | — | CLI/JSON, client-server | локально нет; token/TLS в server | нет | скан образов/ФС, SBOM, misconfig | — | политика исключений, расписание, кэш БД | CONFIRMED (v0.77.0, 2026-12-01) |
| Keycloak | Admin REST (Java client) | **`gocloak` (активен)** | Admin REST | OIDC/OAuth2, service accounts, mTLS | **да (realms)** | realms, clients, users, roles | **OpenAPI admin — да** | realm-per-org провижининг | CONFIRMED |
| Ansible | `ansible-core` + `ansible-runner` (Py) | — | CLI/collections | SSH-ключи, Vault | нет (inventory) | ad-hoc, playbook, facts, vault | нет | запуск из Go, сбор логов, таргетинг | VERIFY (лицензия общеизвестна GPL-3.0) |
| AWX | `awxkit` (Py); REST v2 | — | REST v2 | Basic/токен, OIDC/SAML | **да (organizations)** | launch job template, inventories, credentials | **OpenAPI /api/v2/schema — да** | провижининг org/team, идемпотентность | CONFIRMED (лицензия — VERIFY) |
| Semaphore UI | нет SDK; REST | — | REST v2 | локальные/LDAP; SSO — платно | частично (projects) | шаблоны, inventory, tasks | нет | орг-скоупинг, отмена задач | CONFIRMED (лицензия MIT); активность UNVERIFIED |
| SaltStack | нет SDK; salt-api | community | salt-api | eauth (PAM/LDAP) → token | нет | state.apply, cmd.run, grains | нет | eauth-мост, таргетинг | VERIFY |
| Restic | **Go-библиотека** + rest-server | — | repo v2; REST server | пароль репозитория; basic/TLS | нет (репо на тенанта вручную) | backup, restore, snapshots, prune | — | ключи на org, расписание, верификация | VERIFY (BSD-2-Clause) |
| Kopia | **Go-библиотека** + server API | — | repo v3; server API | пароль репо; users+TLS | частично (users) | snapshot, restore, policy, sync | — | политики на org, квоты | VERIFY (Apache-2.0) |
| Proxmox Backup Server | нет SDK; REST | community | PBS 3.x | тикет + API-токены | частично (datastore/namespaces) | backup, restore, verify, prune | OpenAPI нет | тикет-обновление, квоты | VERIFY (AGPL-3.0) |
| Proxmox VE | нет SDK; REST | `luthermonson/go-proxmox` (Apache-2.0), Telmate | PVE 7/8 REST | тикет + API-токен, 2FA | частично (pools/ACL) | VM start/stop, snapshot, backup, storage | из api-viewer полуавтомат | маппинг VM↔org, аудит операций | CONFIRMED (лицензия клиента) |
| VMware | **`govmomi` (официальный, уже в deps)** | — | vSphere 7.0/8.0 (SOAP+REST) | user/pass, session, SAML | частично (folders/permissions) | power, clone, snapshot, events | OpenAPI (vSphere) | права/роли, ретраи, таски | VERIFY |
| MikroTik RouterOS | нет SDK; REST v7 + binary API | `go-routeros` (MIT, активен) | 7.x REST; 6.x API | Basic, API-SSL | нет | ip/address, firewall, interfaces, dhcp | OpenAPI нет | REST-пути по версиям, хранение кредов | CONFIRMED (лицензия) |
| Active Directory | MS Graph SDK (Go, официальный) для Entra; `go-ldap` для AD DS | — | LDAPv3; Graph v1.0 | LDAP bind (NTLM/Kerberos), OAuth2 client creds | частично (домены/OU) | user CRUD, группы, компьютеры, search | Graph OpenAPI/Kiota — да | GSSAPI/Kerberos, paged search, OU↔org | CONFIRMED (лицензии) |
| Kubernetes | **`client-go` + `controller-runtime`** | — | 1.28–1.3x (±1) | kubeconfig: cert/OIDC/token, mTLS | **да (namespaces + RBAC)** | get/list/watch, apply, exec, logs | OpenAPI + protobuf — да | namespace↔org, лимиты, watch | VERIFY |
| Docker | **moby Go SDK** | — | Engine API v1.4x | socket / TLS client certs | нет | container CRUD, exec, logs, events | OpenAPI (swagger) — да | безопасный proxy, квоты | VERIFY |
| OpenTelemetry | **otel-go SDK + Collector** | — | OTLP 1.x | OTLP headers/TLS/mTLS | нет (tenant через resource) | traces/metrics/logs, экспорт | protobuf (OTLP) — да | tenant-атрибуты, сэмплинг, PII-фильтр | VERIFY |
| VictoriaMetrics | **официальные Go-библиотеки + HTTP API** | Prometheus-клиенты | PromQL/HTTP | vmauth (basic/bearer/JWT), mTLS | да (cluster: accountID) | instant/range, import, алерты | спеки нет | дефолты PromQL, retention | VERIFY |
| Grafana | **`grafana-openapi-client-go`** (генерируемый) | community | 10/11/12 HTTP API | Basic, service-account, OIDC | **да (orgs)** | дашборды, datasources, алерты | OpenAPI — да | org-провижининг, uid-стабильность | VERIFY (клиент — Apache-2.0) |
| osquery | **`osquery-go`** (Thrift) | — | osquery 5.x | TLS-плагины (enroll/node key) | нет | SQL-запросы, distributed, packs | — | таблицы/расписание, энроллмент | VERIFY |
| Fleet | REST + Go-клиент в репозитории | — | Fleet REST (v4) | API-токен, SSO | частично (teams — платно) | hosts, queries, policies, scripts | OpenAPI — VERIFY | team↔org, политики | CONFIRMED (MIT, `ee/` отдельно) |
| LiteLLM | Python-прокси (OpenAI-совместимый) | любой OpenAI-клиент | OpenAI API | virtual/master key; OIDC — платно | частично (teams/keys) | chat/completions, models, keys, budgets | OpenAPI — да | ключи на org, квоты, failover | VERIFY |
| Ollama | **официальный Go-клиент** | Py/JS | Ollama API v1 | локально нет | нет | generate, chat, embed, pull | OpenAPI (docs.api.json) | выбор моделей, лимиты | VERIFY |

### B.1.1 Где нативная мультитенантность помогает, а где нет

| Нативная изоляция | Продукты | Что это меняет |
|---|---|---|
| Да | Keycloak (realms), GLPI (entities), iTop (Organisations), AWX (organizations), Kubernetes (namespaces), Grafana (orgs) | можно один инстанс на несколько организаций с усиленной проверкой |
| Частично | NetBox (tenants), Zammad (groups), PVE/PBS (pools/namespaces), Fleet (teams — платно), Restic/Kopia (репозиторий/пользователь) | обязателен org-скоуп в UnifiedOps |
| Нет | Zabbix, Wazuh, Trivy, MeshCentral, MikroTik, Docker, Ollama, LiteLLM | при нескольких организациях — отдельный инстанс или строгий скоуп |

## B.2 Готовые библиотеки для ядра

> Статус `CONFIRMED` — лицензия получена прямым запросом в этой сессии; `VERIFY` — лицензия общеизвестна, но запрос пришёлся на исчерпанный лимит `api.github.com`; `UNVERIFIED` — данных нет.

| Библиотека | Лицензия SPDX | Заменяет | Вердикт | Статус |
|---|---|---|---|---|
| pgx | MIT | драйвер + пул | ИСПОЛЬЗОВАТЬ (уже есть) | VERIFY |
| sqlc | MIT | типобезопасные запросы вместо ручного scan | ИСПОЛЬЗОВАТЬ | VERIFY |
| Ent | Apache-2.0 | ORM + предикаты | ОЦЕНИТЬ (тяжёлый кодоген) | VERIFY |
| Goose | MIT | мигратор | ИСПОЛЬЗОВАТЬ | CONFIRMED |
| golang-migrate | MIT | мигратор | отклонить (дубль Goose) | VERIFY |
| Atlas | Apache-2.0 | миграции + линтер схем | ОЦЕНИТЬ | UNVERIFIED |
| River | MPL-2.0 | очередь задач на PostgreSQL | ИСПОЛЬЗОВАТЬ | CONFIRMED (api) |
| Asynq | MIT | очередь на Redis | ОЦЕНИТЬ (второй бэкенд) | VERIFY |
| gocron | MIT | планировщик | ИСПОЛЬЗОВАТЬ | VERIFY |
| robfig/cron | MIT | cron-парсер | ОЦЕНИТЬ | VERIFY |
| NATS JetStream | Apache-2.0 | шина событий | отклонить на V1 (новый сервис) | VERIFY |
| Casbin | Apache-2.0 | RBAC/ABAC-движок | ИСПОЛЬЗОВАТЬ | VERIFY |
| OpenFGA | Apache-2.0 | ReBAC | ОЦЕНИТЬ (если права «по объектам») | VERIFY |
| OPA | Apache-2.0 | policy engine | отклонить (избыточен) | VERIFY |
| Cedar | Apache-2.0 | язык политик | ОЦЕНИТЬ (Go-биндинги менее зрелые) | UNVERIFIED |
| SpiceDB | Apache-2.0 | ReBAC-сервис | отклонить (stateful-кластер) | VERIFY |
| coreos/go-oidc | Apache-2.0 | проверка OIDC-токенов | ИСПОЛЬЗОВАТЬ | VERIFY |
| oapi-codegen | Apache-2.0 | генерация серверов/клиентов | ИСПОЛЬЗОВАТЬ | VERIFY |
| pgAudit | PostgreSQL | SQL-аудит на уровне СУБД | ОЦЕНИТЬ (дополнение, не замена) | CONFIRMED |
| immudb | Apache-2.0 | неизменяемый журнал | ОЦЕНИТЬ | UNVERIFIED |
| OpenBao | MPL-2.0 | секреты, шифрование, PKI | ИСПОЛЬЗОВАТЬ | UNVERIFIED (MPL — review) |
| step-ca | Apache-2.0 | внутренний PKI/ACME | ИСПОЛЬЗОВАТЬ | VERIFY |
| Caddy | Apache-2.0 | reverse proxy, авто-TLS | ИСПОЛЬЗОВАТЬ | VERIFY |
| Traefik | MIT | ingress/proxy | ОЦЕНИТЬ (сильнее в k8s) | VERIFY |
| NGINX | BSD-2-Clause | proxy | ОЦЕНИТЬ | VERIFY |
| KrakenD | Apache-2.0 | API-gateway | отклонить (лишний сервис) | VERIFY |
| Envoy | Apache-2.0 | L7-proxy | отклонить (сложность) | VERIFY |
| HTMX | 0BSD | UI-интерактив без SPA | ИСПОЛЬЗОВАТЬ | CONFIRMED |
| ECharts | Apache-2.0 | графики | ИСПОЛЬЗОВАТЬ | VERIFY |
| MkDocs | BSD-2-Clause | документация | ИСПОЛЬЗОВАТЬ | VERIFY |
| BookStack | MIT | база знаний | ОЦЕНИТЬ (PHP+MySQL) | VERIFY |
| Wiki.js | AGPL-3.0 | wiki | отклонить (AGPL+Node) | VERIFY |
| Gotenberg | MIT | HTML→PDF | ИСПОЛЬЗОВАТЬ | VERIFY |
| Mermaid | MIT | диаграммы | ИСПОЛЬЗОВАТЬ | VERIFY |
| Presidio | MIT | PII-анонимизация | ОЦЕНИТЬ | VERIFY |
| pgvector | PostgreSQL | векторный поиск | ИСПОЛЬЗОВАТЬ | VERIFY |
| Qdrant | Apache-2.0 | vector DB | отклонить (pgvector достаточно) | VERIFY |
| LangGraph | MIT | агентные графы | ОЦЕНИТЬ (v2) | VERIFY |
| Langfuse | MIT (`ee/` отдельно) | LLM-трейсинг | ОЦЕНИТЬ (PG+ClickHouse) | VERIFY |
| vLLM | Apache-2.0 | инференс LLM | ОЦЕНИТЬ (GPU) | VERIFY |
| LocalAI | MIT | CPU/GGUF инференс, ARM64 | ОЦЕНИТЬ | VERIFY |
| Testcontainers | MIT | интеграционные тесты | ИСПОЛЬЗОВАТЬ | CONFIRMED |
| Pact | MIT | контрактные тесты | ОЦЕНИТЬ (монолиту избыточно) | VERIFY |
| Schemathesis | MIT | property-based тесты API | ИСПОЛЬЗОВАТЬ | VERIFY |
| WireMock | Apache-2.0 | моки HTTP | ОЦЕНИТЬ (httptest проще) | VERIFY |
| Renovate | AGPL-3.0 | авто-обновления | ОЦЕНИТЬ (self-host сервис) | VERIFY |
| OSV-Scanner | Apache-2.0 | SCA | ИСПОЛЬЗОВАТЬ | VERIFY |
| Syft | Apache-2.0 | SBOM | ИСПОЛЬЗОВАТЬ | VERIFY |
| Cosign | Apache-2.0 | подпись артефактов | ИСПОЛЬЗОВАТЬ | VERIFY |
| ScanCode | Apache-2.0 | лицензионный скан | ИСПОЛЬЗОВАТЬ | VERIFY |
| ORT | Apache-2.0 | SBOM+license оркестратор | отклонить (тяжёл) | VERIFY |
| TUF | MIT | метаданные обновлений | ОЦЕНИТЬ (подписанные обновления) | VERIFY |
| Uptane | Apache-2.0 | OTA-флот | отклонить (избыточен) | UNVERIFIED |

### B.2.1 Что библиотеки не заменяют

Модель доверия агента (mTLS + SPKI + ротация + отзыв); append-only аудит с доказуемостью (immudb/pgAudit только дополняют); изоляцию организаций (свои предикаты + RLS, RLS не заменяет прикладную авторизацию); оркестрацию решений (approvals, state machine, откаты, идемпотентность операций); семантику интеграций. Суммарная экономия по библиотекам — 49–74 ИИ-дня (детали в §8 отчёта и APPENDIX_C, C.4.2).
