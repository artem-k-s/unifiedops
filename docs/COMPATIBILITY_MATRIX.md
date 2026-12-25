# Матрица совместимости компонентов

- status: TO-BE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: architecture

Легенда статусов совместимости: `VERIFIED` — подтверждено документацией/источником; `PROPOSED (E0)` — гипотеза,
проверяется экспериментом E0; `N/A` — неприменимо.

## 1. Продукты и требования

| Продукт | Целевая версия | СУБД | OIDC | Требует K8s | Лицензия | Совместимость с SIS |
|---|---|---|---|---|---|---|
| UnifiedOps Core (Go) — текущая установка | dev / 0.2.x | **PostgreSQL 15.20** | клиент OIDC | нет | Apache-2.0 | **VERIFIED** — фактическое состояние текущей инсталляции |
| UnifiedOps Core (Go) — целевая | 0.2.x | **PostgreSQL 17.12** | клиент OIDC | нет | Apache-2.0 | **PROPOSED (E0)** — совместимость схемы и миграций на 17 не проверена |
| MeshCentral | 1.3.3 | SQLite (по умолчанию) / NeDB / Mongo / AceBase | есть (OIDC) | нет | Apache-2.0 | общий PG **N/A**; DB-файл на продукт — **PROPOSED (E0)** |
| Zabbix | **8.0.1** (latest tag, 2026-12-25) | PostgreSQL / MySQL | SAML/OIDC | нет | AGPL-3.0 | общий PG — **PROPOSED (E0)** |
| GLPI | **12.0.3** (latest tag, 2026-12-25) | **только MySQL/MariaDB** | плагин OIDC | нет | GPLv3 | общий MariaDB — **PROPOSED (E0)** |
| Keycloak | **26.8.4** (latest tag, 2026-12-25) | PostgreSQL / MySQL / MariaDB | — (IdP) | нет | Apache-2.0 | общий PG — **PROPOSED (E0)** |
| Wazuh | 4.x | собственный indexer (OpenSearch) | SAML/OIDC (dashboard) | нет | GPLv2 (+AGPL engine v5) | общий PG **N/A** |
| Trivy | 0.77.x | нет | — | нет | Apache-2.0 | **VERIFIED** (CLI) |
| Restic | 0.1x | объектное хранилище (S3) | — | нет | BSD-2 | S3-совместимость — **PROPOSED (E0)** |
| Kopia | 0.1x | объектное хранилище (S3) | — | нет | Apache-2.0 | S3 — **PROPOSED (E0)** |
| LiteLLM | последний **стабильный** (тег `v1.116.0-rc.1` — RC, не использовать) | PostgreSQL | — | нет | MIT | общий PG — **PROPOSED (E0)** |
| AWX | **24.6.1** (тег GitHub, 2026-12-25; стабильность — VERIFY в E0) | PostgreSQL + Redis | OIDC/SAML | **официально — AWX Operator на Kubernetes/OpenShift; docker-compose — legacy и не гарантируется** | Apache-2.0 | общий PG/Redis — **PROPOSED (E0)**; вариант установки — E0 |
| Semaphore UI | **v2.20.26** (latest tag, 2026-12-25) | PostgreSQL/MySQL/Bolt | нет | нет | MIT | общий PG — **PROPOSED (E0)** |
| VictoriaMetrics | актуальная стабильная | собственное хранилище | — | нет | Apache-2.0 | **PROPOSED (E0)** |
| OTel Collector | актуальная стабильная | нет | — | нет | Apache-2.0 | OTLP — **PROPOSED (E0)** |
| Loki (опц.) | актуальная стабильная | собственное | — | нет | AGPL-3.0 | **PROPOSED (E0)** |
| OpenBao | актуальная стабильная | Raft/файлы (PG — проверить) | OIDC | нет | MPL-2.0 | PG-бэкенд — **UNCONFIRMED** |
| step-ca | актуальная стабильная | SQLite/БД | — | нет | Apache-2.0 | **PROPOSED (E0)** |
| MinIO | date-based releases (`release-…`), semver отсутствует | собственное | — | нет | **AGPL-3.0** | S3 API — **REVIEW** (`LICENSE_POLICY.md`) |
| MkDocs | актуальная стабильная | нет (git) | — | нет | BSD | **VERIFIED** |
| LangGraph (runtime) | **VERIFY**: теги GitHub устарели, версия определяется по PyPI в E0 | — | — | нет | MIT | **PROPOSED (E0)** |
| Ollama / Presidio (ИИ) | **v0.40.26** / **v0.95** (latest tag, 2026-12-25) | — | — | нет | MIT | **PROPOSED (E0)** |
| Temporal (опц.) | актуальная стабильная | PostgreSQL | — | нет | MIT | **PROPOSED (E0)** |

Версии фиксируются по официальным источникам на дату E0; в поставке используются digest-пины, `latest` запрещён.
Пометка «тег GitHub» означает последний **тег репозитория** на дату проверки и **не подтверждает стабильность
релиза**; стабильная версия подтверждается по официальным release notes в E0 и помечается `VERIFY` до этого.

## 2. Правила

1. Одна поддерживаемая мажорная версия продукта на релиз UnifiedOps.
2. `capability probe` при подключении и периодически; несовместимость — отказ от операций с понятной ошибкой.
3. Контрактные тесты выполняются против закреплённой версии в CI.
4. При смене версии зависимости: проверка лицензии + probe + контрактные тесты + отдельный PR.
5. Прямые обращения к внутренним таблицам продуктов запрещены (кроме собственного backup-процесса продукта).
6. Все записи `PROPOSED (E0)` не являются основанием для проектных решений до подтверждения.

## 3. Что проверяется в E0

- Возможность совместного использования PostgreSQL (Zabbix, Keycloak, LiteLLM, AWX) с изоляцией ролей и баз.
- Возможность совместного использования MariaDB (GLPI).
- Совместимость Valkey/Redis (AWX).
- OIDC-совместимость GLPI/Zabbix/Wazuh Dashboard.
- S3-совместимость Restic/Kopia с выбранным объектным хранилищем.
- Фактическое потребление ресурсов общим стеком (10 и 100 устройств).
