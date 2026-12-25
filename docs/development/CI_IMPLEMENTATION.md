# Инкрементальный CI и Verified Evidence — реализация (ARCH-19)

- status: IMPLEMENTED (этап 1–3; переиспользование между запусками выключено по умолчанию)
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: delivery
- задача: #74 · архитектура: `docs/ARCHITECTURE_BASELINE.md` §7 · дизайн: PR #72 (`docs/development/CI_INCREMENTAL.md`)

## 1. Что сделано в этой итерации

| Возможность | Статус | Где |
|---|---|---|
| Documentation-only CI (лёгкий путь) | реализовано | `.github/workflows/quality.yml` (`docs-gate`) |
| Secret-scan документации (trivy fs --scanners secret) | реализовано | `docs-gate` |
| Детерминированная классификация изменений | реализовано | `.github/scripts/ci/classify.py`, `.github/ci/classification-rules.json` |
| Impact Analysis (пути → уровни проверок) | реализовано | там же, покрыто тестами |
| Combined-tree validation | реализовано | `git merge-tree --write-tree`, поле `combined_tree` в evidence |
| Verified Evidence (запись и независимая проверка) | реализовано | `.github/scripts/ci/evidence.py`, job `evidence-verify` |
| Единый обязательный Quality Gate | реализовано | job `quality-gate` |
| Переиспользование артефактов с проверкой идентичности | реализовано для release | `release.yml`: `candidate` → `windows`, digest сверяется с `SHA256SUMS` |
| Разделение уровней CI/QA/security/release | реализовано | уровни `docs, ci, code, security, deployment, release` |
| Метрики (результаты по job и evidence) | реализовано (базовый уровень) | `ci-metrics`, `evidence-summary` artifacts |
| Переиспользование evidence между запусками (cache/lookup) | **выключено** | требует измерений; см. §6 |

## 2. Классификация изменений

Классификатор не смотрит на название PR, автора или подсказки ИИ. Вход — список изменённых файлов с blob-SHA
(`git diff --name-status --no-renames <merge-base> <head>`), правила — `classification-rules.json`.

Уровни: `docs`, `ci`, `code`, `security`, `deployment`, `release`.

Правила классификации заданы по смыслу, а не по расширению:

- `.github/**`, `.github/scripts/**`, `.github/ci/**` → `ci` + `security`;
- `scripts/release/**`, `docs/releases/**` → `release` (release notes входят в подписанный артефакт);
- `docs/protocols/**`, `docs/api/**`, `docs/database/schema.md`, `docs/database/MIGRATION_REGISTRY.md` → `docs_input`
  → `code` + `release` (это входы генераторов/контрактов);
- `control-plane-go/**`, `infra-agent-go/**`, `go.mod/go.sum`, `Makefile`, `Dockerfile*` → `code`, `security`, `release`;
- `go-deployment/**`, `tests/deployment/**`, `pki/**` → `deployment`, `security`, `release`;
- `.agents/**` (инструкции и навыки агентов) → `ci` — изменение навыков исполняет `make check-skills`;
- остальные `*.md`, `docs/**`, `docs/*.csv`, `memory-bank/**`, `AGENTS.md`, `.clinerules` → `docs`.

Неизвестный путь — **fallback на все уровни**. Смешанный набор (docs + код) никогда не считается docs-only.
Пустой набор изменений тоже не считается docs-only.

Fingerprint: `sha256` от отсортированных строк `status\tpath\tblob`; не зависит от порядка вывода git и меняется при
любом изменении содержимого или состава файлов.

## 3. Документационный уровень (лёгкий путь)

Для PR, где все изменения — документация, выполняются только:

1. самотест инструментов CI (`selftest.py`, 31 unit-тест, без сети и Docker);
2. классификация;
3. `docs-gate`: `git diff --check`, проверка **добавленных строк** (относительные ссылки, секреты), структура
   Markdown и метаданные **только для новых файлов**, плюс `trivy fs --scanners secret` по изменённым документам;
4. запись evidence уровня `docs`;
5. независимая проверка evidence и Quality Gate.

Ориентир — 1–2 минуты. Go, PostgreSQL, Docker-образы, релизные сборки и native QA не запускаются.

## 4. Evidence

Один файл на уровень: `evidence/<level>.json`. Обязательные поля: `schema_version`, `level`, `status`, `sha`,
`fingerprint`, `combined_tree`, `recorded_at` и (при наличии) `artifact_digest`, `suite`, `toolchain`, `os_arch`,
`runner`, `note`, `justification`, `reused_from`.

Статусы и правила приёмки:

| Статус | Значение | Gate |
|---|---|---|
| `EXECUTED_PASS` | проверка выполнена в этом запуске | принимается |
| `EXECUTED_FAIL` | выполнена и провалена | **не принимается** |
| `REUSED_VERIFIED` | результат переиспользован | принимается только при `reused_from.sha`, `reused_from.run`, `inputs_match` и сохранённом исходном SHA |
| `NOT_APPLICABLE` | проверка не применима | только с заполненным `justification` |
| `REQUIRED_PENDING` | обязательная проверка отсутствует | **не принимается** |
| `INVALIDATED` | evidence устарел/недостоверен | **не принимается** |

Пропущенная проверка никогда не считается успешной. Evidence сверяется по точному SHA, fingerprint и
independently пересчитанному combined-tree; `schema_version` и `level` записи проверяются, пустой набор обязательных
уровней — ошибка (fail-closed), а `Quality Gate` дополнительно требует, чтобы каждый обязательный уровень был
произведён job'ом со статусом `success`, а не `skipped`.

## 5. Combined-tree validation

Значение combined-tree попадает в evidence, но **не принимается на веру**: `evidence-verify` пересчитывает его
самостоятельно (`git merge-tree --write-tree <base> <head>`, база — актуальный base branch) и сравнивает с evidence.
Пустое значение (невозможность вычислить) — красный gate, а не пропуск сверки. Это закрывает случай, когда PR был
проверен на устаревшей базе.

## 6. Что намеренно не включено

Переиспользование evidence **между запусками** (поиск ранее подтверждённого результата по fingerprint и пропуск
проверки) спроектировано, но выключено: сначала нужны измерения и подтверждение, что fingerprint покрывает все
значимые входы. До включения обязательные проверки выполняются всегда. Включение — отдельное изменение с
собственным evidence и тестами.

### 6.1 Критерии включения cross-run reuse

Переиспользование (`REUSED_VERIFIED`) допустимо только при одновременном выполнении **всех** условий; несоблюдение
любого — `INVALIDATED` и обязательный повторный прогон:

1. **Идентичность изменений:** `fingerprint` совпадает (sha256 от отсортированных `status\tpath\tblob`), то есть тот
   же состав и содержимое изменённых файлов; «похожий» diff не принимается.
2. **Идентичность дерева:** `combined_tree` совпадает с independently пересчитанным в текущем запуске значением;
   сдвиг базовой ветки инвалидирует evidence.
3. **Идентичность входов проверки:** уровень, состав `suite`, toolchain и его версия (образ/бинарь, digest), `os_arch`
   и класс runner, версии зависимостей и файлов блокировки (`go.sum`, версии actions), а также digest исходного
   evidence-артефакта. Список входов фиксируется в самом evidence, а не в описании PR.
4. **Происхождение:** заполнены `reused_from.sha` (исходный SHA) и `reused_from.run` (id запуска), `inputs_match=true`,
   сохранён исходный `sha`, есть ссылка на артефакт и его digest. Пустые поля — красный gate, а не «нет данных».
5. **Только успех:** переиспользуется исключительно `EXECUTED_PASS`. `EXECUTED_FAIL`, `REQUIRED_PENDING`,
   `NOT_APPLICABLE` без `justification` и `INVALIDATED` не переиспользуются никогда.
6. **Детерминизм:** проверка не зависит от сети, времени запуска и случайности либо использует только
   зафиксированные по версии/digest входы. Недетерминированные проверки переиспользованию не подлежат.
7. **Уровни с особым режимом:** `security` и `release` между запусками **не переиспользуются** — они выполняются
   всегда (ослабление security-гейта запрещено); внутри одного запуска допускается передача артефактов с проверкой
   digest.

### 6.2 Условия инвалидации

Evidence считается `INVALIDATED` (и проверка выполняется повторно) при любом из событий:

- изменился `fingerprint` или `combined_tree`, либо базовая ветка ушла вперёд после записи evidence;
- изменились workflow, `.github/scripts/ci/**`, версии используемых actions, toolchain, образ, `os_arch` или класс
  runner;
- изменилась версия зависимости, файл блокировки, конфигурация сборки;
- истёк срок жизни evidence: TTL записи задаётся явно и не превышает retention артефакта (30 дней); по умолчанию
  предлагается 7 дней;
- исходный артефакт отсутствует, истёк или его digest не совпадает с записанным в evidence;
- выполнен аварийный/ручной обход (`ARCH19_FORCE_FULL=true`, `force_full`) — такой запуск ничего не переиспользует;
- evidence не прошёл независимую проверку (`evidence-verify`): несовпадение SHA, `schema_version`, `level`, пустой
  набор обязательных уровней;
- для evidence E0: после прогона изменилась исполняемая логика `scripts/e0/checks/<ID>/check.sh` — статус
  инвалидируется и нужен перепрогон; meta-only правки (`evidence_run`, `blocked_reason`, лимит runner minutes)
  сами по себе PASS не создают и не превращают `EXECUTED_FAIL` в `REQUIRED_PENDING` (такое изменение должно быть
  явно отражено в #86 вместе со ссылкой на прогон).

Включение reuse остаётся отдельным изменением: оно должно добавить поиск/кэш, негативные тесты (подмена входа
инвалидирует evidence, исходный SHA сохраняется, отсутствие evidence блокирует merge) и собственное evidence. **До
включения поведение не меняется: обязательные проверки выполняются всегда, и пропуск не считается PASS.**

## 7. Метрики и первые измерения

Собирается базовый набор: результаты job (`ci-metrics`), статусы evidence (`evidence-summary`), длительность
тяжёлых уровней (`note=duration_seconds` в evidence). Runner minutes по истории запусков берутся из GitHub Actions
API, без дополнительных прогонов.

Измерения на реальных запусках (2026-12-25):

| Сценарий | Запуск | Job-minutes | Стенные минуты |
|---|---|---|---|
| Старый полный конвейер на документационном PR #83 | 51776309270 | 10,4 | ~6,5 |
| Новый конвейер на PR #84 (документация + CI; продуктовый код не менялся) | 51781403869 | **2,7** | **2,8** |
| Новый конвейер, полный прогон всех уровней (ручной, `force_full`) | 51781410034 | 6,4 | 6,4 |
| Новый конвейер, чисто документационный PR #88 (docs-only light path) | 51790293597 | **0,6** | **0,9** |

Первый обычный документационный PR после слияния лёгкого пути измерен: run 51790293597, PR #88
(`docs/development/CI_IMPLEMENTATION.md`, одна правка, `docs_only=true`, `levels=[docs]`). Четыре job'а выполнены
(`Classify changes` 11 с, `Documentation gate` 10 с, `Evidence verification` 8 с, `Quality Gate` 8 с), пять
пропущены (`Go, PostgreSQL and repository checks`, `Secrets, dependencies and container image`,
`PostgreSQL 15 deployment and recovery`, `Release candidate`, `Release evidence`). Суммарное время job'ов — 37 с
(**0,6 job-minutes**, при тарификации с округлением по job'ам — 4 минуты), стенные — 54 с.

Экономия на PR без изменений продуктового кода: **−7,7 job-minutes (−74 %)** относительно старого полного конвейера;
на чисто документационном PR — **−9,8 job-minutes (−94 %)** (10,4 → 0,6). Уровни `code`, `security`, `deployment`,
`release` не исполняются, `evidence` уровня `docs` записан как `EXECUTED_PASS` без переиспользования результат
(`reused_from.inputs_match=false`, пустой `reused_from.sha`).

## 7.1 Результаты приёмки механизма

- Полный прогон всех уровней: run 51781410034 — 10/10 jobs success, включая `Release candidate / windows`,
  `Release evidence`, `Evidence verification` и `Quality Gate`.
- PR-прогон: run 51781403869 — `Go, PostgreSQL` и `PostgreSQL 15 deployment` и `Release candidate` корректно
  **пропущены** (skipping), при этом `Documentation gate`, `security`, `Evidence verification` и `Quality Gate` — pass.
- Отмена/пропуск проверки не даёт зелёный статус: при отсутствии обязательного evidence `Evidence verification` и
  `Quality Gate` падают (проверено на run 51778961676 и 51780565489, где пропуск из-за падения вышестоящего job
  приводил к красному gate).
- Подделка evidence не проходит: несовпадение SHA, fingerprint или combined-tree отклоняется валидатором
  (покрыто unit-тестами).

## 7.2 Измерение лёгкого пути (docs-only)

Протокол измерения: обычный PR, который меняет **только** документацию (`*.md` в `docs/`), без `ARCH19_FORCE_FULL`,
без ручного `workflow_dispatch` и без искусственных повторов. Фиксируется по факту прогона:

- набор job'ов и их статусы (`success` / `skipped`);
- job-minutes (сумма длительностей job'ов) и стенные минуты;
- какие тяжёлые уровни (`code`, `security`, `deployment`, `release`) пропущены и почему.

Результат первого измерения — строка `run 51790293597` в таблице §7: `docs_only=true`, `levels=[docs]`, 4 job'а
выполнены и 5 пропущены, 0,6 job-minutes и 0,9 стенных минут. Расхождение с прежней оценкой `≈1,3 job-minutes`
объясняется тем, что оценка включала запас на `security`, который на docs-only не запускается. Повторное измерение
на новом docs-only PR не требуется: классификация детерминирована, а стоимость прогона подтверждается метриками.

## 8. Локальная проверка без запуска CI

```bash
python3 .github/scripts/ci/selftest.py
python3 .github/scripts/ci/classify.py --base origin/main --head HEAD
python3 .github/scripts/ci/docs_checks.py --base origin/main --head HEAD
python3 .github/scripts/ci/evidence.py validate --dir evidence --require docs --expected-sha "$(git rev-parse HEAD)"
```

## 8.1 Исправления по результатам независимого QA

| Замечание | Исправление |
|---|---|
| Документационный gate падал на 29 существующих документах | проверки ограничены добавленными строками; структура и метаданные — только для новых файлов (grandfathering без ослабления новых требований) |
| Fail-open при пустом наборе evidence | пустой `--require` — ошибка; пустые `levels` — ошибка классификации; gate требует уровень → job `success` |
| Выпали `check-skills` и `check-changed-doc-links` | уровень `ci` исполняет оба; `.agents/**` классифицируется как `ci` |
| combined-tree сверялся сам с собой | пересчитывается независимо в `evidence-verify`; пустое значение — fail |
| secret-scan не работал для docs-only | добавлен `trivy fs --scanners secret` по изменённым документам |

## 9. Ограничения

- Classification rules — единственный источник истины; ослабление правил (например, «все `.md` — docs-only»)
  запрещено без отдельного решения и теста.
- `ARCH19_FORCE_FULL=true` — аварийный обход классификации (запускает все уровни), а не пропуск проверок.
- Изменение workflows enforcement-а возможно только через PR с зелёным Quality Gate.

## 10. Публичный репозиторий: правила безопасности CI

Репозиторий переведён в **public**. Это меняет модель угроз CI:

- Внешние pull request из форков **не получают секреты** и привилегированные токены; в проекте они и не используются —
  workflows работают с `permissions: contents: read` (+ `actions: read` для артефактов).
- Для `pull_request` GitHub использует workflow-файлы **из базовой ветки** (для форков — из main), поэтому внешний PR
  не может подменить классификатор, evidence-проверку или Quality Gate: изменения enforcement-файлов проверяются
  отдельным PR и требуют зелёного gate.
- `pull_request_target` не используется: код PR не исполняется с правами записи.
- Секреты, токены, клиентские данные и чувствительные логи в репозиторий не попадают (secret-scan в `security` и в
  `docs-gate`); артефакты — с digest и provenance.
- Локальные/self-hosted runners не используются; нативные прогоны не запускаются.
- Инкрементальный CI, переиспользование артефактов и лимит бюджета E0 сохраняются независимо от бесплатных
  GitHub-hosted runners: экономия — не причина ослаблять проверки.

Required check `Quality Gate` включён в branch protection (strict, linear history, запрет force-push и удаления main).