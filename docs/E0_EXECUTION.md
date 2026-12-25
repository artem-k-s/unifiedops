# Исполнение E0 в облачных runners (ARCH-19 harness)

- status: ACTIVE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: delivery
- родительская карточка: #86 · план: [E0_PLAN.md](E0_PLAN.md) · бюджет: 280 runner minutes (лимит 300), до 10 календарных дней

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
| **Итого** | **20** | **280** |

B-18 и B-19 уже подтверждены evidence ARCH-19 (PR #84): повторный прогон не выполняется, статус `REUSED_VERIFIED` со
ссылкой на run 51786393296; при изменении CI-инструментов проверка выполняется повторно.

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

## 6. Статус проверок потока C (Delivery & QA)

| Проверка | Статус | Основание |
|---|---|---|
| B-14 Лицензии/NOTICE/модель поставки | `EXECUTED_PASS` | офлайн-гейт `scripts/e0/checks/B-14/` (LICENSE, `THIRD-PARTY.md`, версии + `h1:` из `go.sum`, digest образов, классы P/C/SA/NC); сеть и Docker не используются |
| B-15 Установка/обновление/бэкап/восстановление | `REQUIRED_PENDING` | нужен полный стек и чистый хост для измерения RTO/RPO и проверки откатa; сценарии `tests/deployment/*` входят в отдельный deployment-прогон `quality.yml` |
| B-16 Потребление ресурсов Minimal/Standard | `REQUIRED_PENDING` | нужны утверждённые бюджеты RAM/CPU и стенд со сбором метрик; значения профилей в `docs/architecture/INSTALL_PROFILES.md` — `PROPOSED (E0)` |
| B-18 Impact Analysis | `REUSED_VERIFIED` | evidence ARCH-19, run 51786393296 |
| B-19 Verified Evidence reuse | `REUSED_VERIFIED` | evidence ARCH-19, run 51786393296 |

`REQUIRED_PENDING` — невыполненная проверка, а не PASS: B-15 и B-16 остаются блокерами до решения владельца о
full-stack стенде/native runner и утверждении бюджетов ресурсов. Инвентаризация поставки для B-14 — `THIRD-PARTY.md`
(классификация P/C/SA/NC и обязанности по модели поставки).
