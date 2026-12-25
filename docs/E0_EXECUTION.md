# Исполнение E0 в облачных runners (ARCH-19 harness)

- status: ACTIVE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: delivery
- родительская карточка: #86 · план: [E0_PLAN.md](E0_PLAN.md) · бюджет: 283 runner minutes (лимит 300), до 10 календарных дней

## 1. Как устроено

- `.github/workflows/e0.yml` — ручной запуск: `checks` (пусто = все 20), матрица до 3 параллельных проверок.
- `scripts/e0/checks/<ID>/meta.json` — метаданные проверки (поток, лимит runner minutes, зависимости, критерий PASS).
- `scripts/e0/checks/<ID>/check.sh` — сама проверка. Контракт кодов выхода:
  - `0` → `EXECUTED_PASS`
  - `2` → `REQUIRED_PENDING` (не реализовано или нет предусловий)
  - иначе → `EXECUTED_FAIL`
- `scripts/e0/run-check.sh` — запускает проверку с таймаутом, пишет `e0-evidence/<ID>.json`.
- `scripts/e0/select.py`, `scripts/e0/selftest.py` — выбор проверок и проверка целостности реестра (бюджет, метаданные).

Запуск (облачный runner, нативный не используется):

```bash
gh workflow run e0.yml --ref <branch> -f checks=B-01,B-07
gh run watch <run-id>
```

Evidence каждой проверки сохраняется артефактом `e0-evidence-<ID>`; сводка — `e0-summary.md`.

## 2. Владение проверками (без дублирования)

| Поток | Проверки | Runner minutes |
|---|---|---|
| A — Core & Security | B-01, B-07, B-08, B-12, B-13, B-20 | 90 |
| B — Integrations & UI | B-02, B-03, B-04, B-05, B-06, B-09, B-10, B-11, B-17 | 120 |
| C — Delivery & QA | B-14, B-15, B-16, B-18, B-19 | 70 |
| **Итого** | **20** | **283** |

B-06: лимит увеличен владельцем до 8 минут (первый boot NetBox ~4 мин). B-18 и B-19 уже подтверждены evidence ARCH-19 (PR #84): повторный прогон не выполняется, статус `REUSED_VERIFIED` со
ссылкой на run 51786393296; при изменении CI-инструментов проверка выполняется повторно.

### 2.1 Фактические статусы после двух циклов (2026-12-25)

Источники: поток A — run 51794659150 (SHA `d4b8651`), поток B — run 51794596296 (SHA `97299ba`), поток C — run
51791785857 (SHA `f5c2cdb`); статусы сверены с артефактами `e0-evidence-<ID>` и `e0-summary` этих прогонов.

| Проверка | Статус | Evidence / основание |
|---|---|---|
| B-01 River | `REQUIRED_PENDING` | River не реализован (нет зависимости, worker-режима, river-схемы); `blocked_reason` в `meta.json` |
| B-02 SDK из OpenAPI | `REQUIRED_PENDING` | в репозитории нет machine-readable OpenAPI; генератор только protobuf/gRPC |
| B-03 MeshCentral | `REQUIRED_PENDING` | контейнер разворачивается (TLS UI, `/health.ashx` 200, digest), но нужна вторая машина с агентом и admin-аккаунт |
| B-04 Zabbix API | `EXECUTED_PASS` | login, `host.create` (2), pagination/ordering, maintenance create/get/delete, `problem.get`, деградация и восстановление (findings: `offset` игнорируется — нужен keyset-paging) |
| B-05 GLPI | `EXECUTED_PASS` | auto-install, application token, Computer, Ticket с ITIL-полями, связь Item_Ticket Computer↔Ticket, read-back |
| B-06 NetBox | `EXECUTED_FAIL` | стенд поднялся, но REST API не готов за 240 с (первый boot ~271 с) — таймаут ожидания, не подтверждённый FAIL продукта; лимит поднят до 8 мин, окно ожидания в `check.sh` не изменено — нужен перепрогон после правки логики |
| B-07 OIDC/MFA | `REQUIRED_PENDING` (не подтверждён прогоном) | evidence run 51794659150: `EXECUTED_FAIL` на шаге TOTP-входа (`invalid_grant`); в `main` статус изменён коммитом `7faac50`, который меняет и `B-07/check.sh` (`exit 2` вместо `fail`) — этот путь не исполнялся, нужен перепрогон |
| B-08 SIS | `EXECUTED_PASS` | два PostgreSQL 16: изоляция ролей и БД, независимый restore одной БД, перенос по конфигурации, явная деградация |
| B-09 Semaphore/Ansible | `EXECUTED_PASS` | cookie-сессия, project/template/inventory, task `success` с verifiable output, отказ raw command (HTTP 400) |
| B-10 iTop вместо провайдера | `REQUIRED_PENDING` | нет provider-контракта, реестра провайдеров и адаптера iTop в коде |
| B-11 Смена экземпляра | `REQUIRED_PENDING` | нет asset registry с `provider_ref`, natural-key reconciliation и маршрутизации по scope |
| B-12 Tenant isolation | `EXECUTED_PASS` | сборка control plane, продакшн-схема, 18 негативных тестов (0 обходов, 0 skip); провайдерский уровень — pending вместе с адаптерами |
| B-13 Отказоустойчивость интеграций | `REQUIRED_PENDING` | провайдерских адаптеров в репозитории нет — отказ инжектировать некуда |
| B-14 Лицензии/NOTICE | `EXECUTED_PASS` | офлайн-гейт `scripts/e0/checks/B-14/` + `THIRD-PARTY.md` (48 зависимостей, 8 образов, классы P/C) |
| B-15 Установка/обновление/бэкап/восстановление | `REQUIRED_PENDING` | нужен чистый хост и полный стек с измерением RTO/RPO и проверкой отката |
| B-16 Потребление ресурсов | `REQUIRED_PENDING` | частичное измерение стендовых контейнеров Zabbix/GLPI/NetBox/Keycloak как входные данные; бюджеты профилей не утверждены |
| B-17 ИИ read-only | `REQUIRED_PENDING` | нет AI-интеграции (LiteLLM, цитаты источников, бюджет, аудит вызовов) |
| B-18 Impact Analysis | `REUSED_VERIFIED` | evidence ARCH-19, run 51786393296 |
| B-19 Verified Evidence reuse | `REUSED_VERIFIED` | evidence ARCH-19, run 51786393296 |
| B-20 Независимый архив аудита | `EXECUTED_PASS` | S3-стенд с Object Lock (SeaweedFS, digest в evidence): append-only хеш-цепочка, retention/legal hold, отказ удаления, детект подмены, restore-drill 15 событий |

Сводка: `EXECUTED_PASS` — 7 (B-04, B-05, B-08, B-09, B-12, B-14, B-20); `EXECUTED_FAIL` — 1 (B-06, таймаут
стенда); `REQUIRED_PENDING` — 10; `REUSED_VERIFIED` — 2. Итоговый прогон потока A: 6 runner minutes, потока B:
10 runner minutes, потока C: 0 (проверки уложились в секунды).

Оговорки по провенансу evidence: `REQUIRED_PENDING` — не PASS. Evidence привязано к SHA ветки прогона; после
прогона в `main` попали только meta-правки (`evidence_run`, `blocked_reason`, лимит B-06), кроме B-07, где
коммит `7faac50` меняет и исполняемую логику — поэтому B-07 в `main` считается не подтверждённым до перепрогона.
Стенды используют `:latest` (MeshCentral, SeaweedFS) с зафиксированным в evidence digest — для повторяемости
рекомендуется пиннинг по digest в `check.sh`.

## 3. Правила

1. Проверки выполняются **только** в облачных runners; нативные прогоны — по отдельному разрешению владельца.
2. Проверка подтверждает сценарий (результат, деградация, отказ), а не факт запуска контейнера.
3. Секреты и клиентские данные в проверки не попадают; используются эфемерные пароли и тестовые фикстуры.
4. Один поток — одна область файлов: `scripts/e0/checks/<ID>/`. Общие файлы (`e0.yml`, `run-check.sh`, `select.py`)
   меняются только по согласованию, чтобы не блокировать другие потоки.
5. Каждая проверка укладывается в свой лимит runner minutes; превышение фиксируется как блокер бюджета.
6. Результат проверки фиксируется в #86 (статус, run id, ссылка на evidence) и в `docs/E0_PLAN.md` при изменении
   вывода.
7. Пропуск не считается PASS: `REQUIRED_PENDING` — не выполненная проверка.
8. Изменение исполняемой логики `check.sh` после прогона инвалидирует статус проверки: нужен перепрогон.
   Meta-only правки (`evidence_run`, `blocked_reason`, лимиты runner minutes) допустимы без прогона, но не
   превращают `EXECUTED_FAIL` в PASS и фиксируются в #86.

## 4. Что делать потоку

1. Взять свои ID из таблицы §2.
2. Реализовать `scripts/e0/checks/<ID>/check.sh` (идемпотентно, с понятным выводом PASS/FAIL).
3. Локально проверить `python3 scripts/e0/selftest.py` и, при возможности, `bash scripts/e0/run-check.sh <ID>`.
4. Запустить в облаке: `gh workflow run e0.yml --ref <branch> -f checks=<ID,...>`.
5. Приложить run id и результат в #86; при FAIL — решение: исправить, `EXCEPTION` (срок и план) или отказ от
   компонента.

## 5. Ограничения

- Workflow `e0.yml` не запускается на `pull_request` — только вручную, чтобы не расходовать runner minutes.
- `E0` не заменяет `Quality gates`: обычные PR проходят обычный классификатор.
- Переиспользование evidence между запусками E0 не включено; ссылка на предыдущий run допустима только как
  `REUSED_VERIFIED` с доказанной неизменностью входов.

## 6. Блокеры B-15 и B-16 (поток C)

Статусы — в §2.1. `REQUIRED_PENDING` — невыполненная проверка, а не PASS:

- **B-15:** нужен чистый хост и полный стек (PostgreSQL, собранный Control Plane, PKI, каталог бэкапа) с измерением
  RTO/RPO и проверкой отката; переиспользуемые сценарии `tests/deployment/*` — отдельный deployment-прогон
  `quality.yml`, а не одна проверка в `e0.yml`.
- **B-16:** нужны утверждённые владельцем бюджеты RAM/CPU и стенд профиля с окном нагрузки. Сделано частичное
  измерение (`measure.py`): фактические cgroup-метрики контейнеров тех же версий, что в проверках A/B
  (Zabbix 7.0 + MariaDB, GLPI 10.0.28 + MariaDB, Keycloak 26.8.4; NetBox v4.7.8 поднимался, но не отдал HTTP
  за 380 с — исключён, без оценок), отчёт — `e0-evidence/B-16-measurement.md`. Прогон 51800906133 (`461acb6`,
  8 runner minutes); источник метрик — `cgroup-v2`, окно выборки 10 с после стабилизации: MariaDB 361 MiB /
  Zabbix server 78 MiB / Zabbix web 31 MiB, MariaDB 229 MiB / GLPI 56 MiB, Keycloak 704 MiB (peak 992 MiB),
  CPU в простое < 0,002 ядра на контейнер.
  Это входные данные для бюджетов, а не подтверждение профилей Minimal/Standard.
