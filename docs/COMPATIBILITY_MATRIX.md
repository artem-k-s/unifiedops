# Матрица совместимости и реестр версий

- status: TO-BE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: architecture

Политика — [LATEST_STABLE_POLICY.md](LATEST_STABLE_POLICY.md). Статусы: `AS-IS` · `TO-BE` · `PROPOSED` · `VERIFIED` ·
`EXCEPTION` (определения — в политике).

## 1. Реестр

Колонки: компонент · текущая (`AS-IS`) · последняя стабильная · целевая · источник · лицензия · совместимость ·
уязвимости · риск · решение · этап обновления.

| Компонент | AS-IS | Последняя стабильная | Целевая | Источник | Лицензия | Совместимость | Уязвимости | Риск | Решение | Этап |
|---|---|---|---|---|---|---|---|---|---|---|
| Go toolchain | 1.26.0 (`go.mod`), 1.27.5 (builder) | определяется в E0 (go.dev) | единая актуальная стабильная | go.dev | BSD-3 | **PROPOSED** | по E0 | средний (рассинхрон CI/релиза) | TO-BE | 1–2 |
| gRPC / protobuf | 1.85.0 / 1.36.12 | E0 (proxy.golang.org) | последняя стабильная | proxy.golang.org | Apache-2.0/BSD | **PROPOSED** | по E0 | низкий | TO-BE | 3 |
| `protoc`, `protoc-gen-go*` | 31.1 / 1.36.12 / 1.6.2 | E0 (GitHub releases) | последняя стабильная | GitHub releases | BSD/Apache | **PROPOSED** | по E0 | низкий | TO-BE | 2 |
| PostgreSQL (текущая инсталляция) | **15.20** | — | — | `postgresql.org/versions.json` | PostgreSQL | **VERIFIED** | по E0 | — | AS-IS | — |
| PostgreSQL (целевая) | — | 18.x/17.x (E0) | последняя поддерживаемая стабильная | `postgresql.org/versions.json` | PostgreSQL | **PROPOSED (E0)** | по E0 | высокий (major upgrade) | TO-BE | 4 |
| pgx | 5.9.0 | E0 | последняя стабильная | proxy.golang.org | MIT | **PROPOSED** | по E0 | средний | TO-BE | 3 |
| MariaDB (для GLPI) | — | E0 | последняя стабильная | mariadb.org | GPLv2 | **PROPOSED** | по E0 | средний | TO-BE | 4 |
| Valkey/Redis | — | E0 | последняя стабильная | valkey.io | BSD-3 | **PROPOSED** | по E0 | средний | TO-BE | 4 |
| Alpine (runtime) | 3.25.1 | E0 | последняя стабильная | alpine-linux releases | MIT/BusyBox GPL | **PROPOSED** | по E0 | низкий | TO-BE | 2 |
| MeshCentral | — | 1.3.3 (тег, стабильность VERIFY) | 1.3.x актуальная | GitHub releases | Apache-2.0 | **PROPOSED (E0)** | по E0 | низкий | TO-BE | 5 |
| Zabbix | — | 8.0.1 (тег, VERIFY) | последняя стабильная | zabbix.com | AGPL-3.0 | **PROPOSED (E0)** | по E0 | средний | TO-BE | 5 |
| GLPI | — | 12.0.3 (тег, VERIFY) | последняя стабильная | glpi-project.org | GPLv3 | **PROPOSED (E0)** | по E0 | средний | TO-BE | 5 |
| Wazuh | — | E0 | последняя стабильная | wazuh.com | GPLv2/AGPL | **PROPOSED (E0)** | по E0 | средний | TO-BE | 5 |
| Trivy | 0.69.3 (CI) | 0.77.0 (тег, VERIFY) | последняя стабильная | GitHub releases | Apache-2.0 | **PROPOSED** | по E0 | низкий | TO-BE | 1 |
| Keycloak | — | 26.8.4 (тег, VERIFY) | последняя стабильная | keycloak.org | Apache-2.0 | **PROPOSED (E0)** | по E0 | средний | TO-BE | 5 |
| AWX / Semaphore | — | 24.6.1 / 2.20.26 (теги, VERIFY) | выбор в E0 | GitHub releases | Apache-2.0 / MIT | **PROPOSED (E0)** | по E0 | высокий (K8s для AWX) | TO-BE | 5 |
| LiteLLM | — | стабильная (RC `v1.116.0-rc.1` запрещён) | последняя стабильная | GitHub releases | MIT | **PROPOSED (E0)** | по E0 | средний | TO-BE | 5 |
| Ollama / Presidio | — | 0.40.26 / 0.95 (теги, VERIFY) | последние стабильные | GitHub releases | MIT | **PROPOSED (E0)** | по E0 | низкий | TO-BE | 5 |
| LangGraph | — | E0 (PyPI) | последняя стабильная | PyPI | MIT | **PROPOSED (E0)** | по E0 | средний | TO-BE | 5 |
| MinIO / S3-провайдер | — | E0 | минимум AGPL `REVIEW` | официальный канал | **AGPL-3.0** | **PROPOSED (E0)** | по E0 | средний (лицензия) | TO-BE | 4 |
| step-ca / OpenBao | — | E0 | последние стабильные | официальные каналы | Apache-2.0 / MPL-2.0 | **PROPOSED (E0)** | по E0 | средний | TO-BE | 4 |
| VictoriaMetrics / OTel Collector / Loki | — | E0 | последние стабильные | официальные каналы | Apache-2.0 / AGPL | **PROPOSED (E0)** | по E0 | низкий | TO-BE | 4 |
| Bootstrap / Alpine.js / иконки | 5.3.0 / 3.x / FontAwesome 6.4.0 (CDN) | E0 (npm) | последние стабильные, **локальные ассеты** | npm | MIT | **PROPOSED** | по E0 | средний (CDN/offline) | TO-BE | 6 |
| MkDocs | — | E0 | последняя стабильная | PyPI | BSD | **PROPOSED** | по E0 | низкий | TO-BE | 6 |
| GitHub Actions | SHA-пиннинг | E0 (актуальные major) | последние стабильные, SHA | GitHub | MIT | **PROPOSED** | по E0 | средний | TO-BE | 2 |
| Runner images | `ubuntu-24.04`, `windows-2022` | E0 (актуальные) | актуальные hosted images | GitHub | — | **PROPOSED** | — | низкий | TO-BE | 2 |
| Syft / OSV-Scanner | — | E0 | последние стабильные | GitHub releases | Apache-2.0 | **PROPOSED** | — | низкий | TO-BE | 1 |
| ОС и архитектуры | Windows 10/11, Server 2019/2022; Linux; amd64/arm64 | E0 (жизненный цикл) | поддерживаемые ОС и обе архитектуры | официальные lifecycle-каналы | — | **PROPOSED (E0)** | — | средний | TO-BE | 6 |

| **River** (очередь на PostgreSQL) | — | E0 (GitHub releases) | последняя стабильная | GitHub releases | MPL-2.0 | **PROPOSED (E0)** | по E0 | низкий | TO-BE (ADR-0016) | 3 |
| Goose (мигратор) | свои скрипты | E0 | последняя стабильная | GitHub releases | MIT | **PROPOSED** | по E0 | низкий | TO-BE (постепенно) | 3 |
| Casbin (RBAC) | свои проверки | E0 | последняя стабильная | GitHub releases | Apache-2.0 | **PROPOSED** | по E0 | средний | CONDITIONAL: только при доказанной выгоде | 3 |
| sqlc / oapi-codegen | вручную | E0 | последние стабильные | GitHub releases | MIT / Apache-2.0 | **PROPOSED** | по E0 | низкий | TO-BE (постепенно) | 3 |
| Caddy (edge) | нет | E0 | последняя стабильная | GitHub releases | Apache-2.0 | **PROPOSED** | по E0 | низкий | опциональный модуль | 4 |
| HTMX / ECharts | CDN-ассеты | E0 (npm) | последние стабильные, локально | npm | 0BSD / Apache-2.0 | **PROPOSED** | по E0 | низкий | TO-BE (локальные ассеты) | 6 |
| Gotenberg (PDF) | нет | E0 | последняя стабильная | GitHub releases | MIT | **PROPOSED** | по E0 | низкий | опциональный модуль | 6 |
| CUE | нет | E0 | последняя стабильная | cuelang.org | Apache-2.0 | **PROPOSED** | — | средний | **CANDIDATE (O-01)**, не обязателен | 3 |
| Kestra | нет | E0 | последняя стабильная | GitHub releases | Apache-2.0 (ядро; EE отдельно) | **PROPOSED** | по E0 | средний | **DEFER**: кандидат фазы 2, не зависимость V1 | — |
| NetBox | нет | E0 | последняя стабильная | GitHub releases | Apache-2.0 | **PROPOSED (E0)** | по E0 | низкий | TO-BE: сеть/IPAM/DCIM, read-only | 5 |

## 2. Правила

1. Последняя официальная стабильная версия предпочтительна; «последний тег GitHub» стабильность не подтверждает.
2. Одна поддерживаемая мажорная версия продукта на релиз UnifiedOps.
3. `capability probe` при подключении и периодически; несовместимость — понятная ошибка, не «тихая» деградация.
4. Контрактные тесты выполняются против закреплённой версии в CI.
5. При смене версии зависимости: проверка лицензии + probe + контрактные тесты + отдельный PR с планом отката.
6. Прямые обращения к внутренним таблицам продуктов запрещены (кроме собственного backup-процесса продукта).
7. Все записи `PROPOSED` не являются основанием для проектных решений до подтверждения в E0.

## 3. Что проверяется в E0

Фактические последние стабильные версии и совместимость по каждому компоненту; отдельно — совместное использование
PostgreSQL (Core/Keycloak/LiteLLM/AWX), MariaDB (GLPI), Valkey (AWX), OIDC (GLPI/Zabbix/Wazuh Dashboard), S3
(Restic/Kopia), а также потребление ресурсов общим стеком на 10 и 100 устройствах.
