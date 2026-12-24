# Incremental CI и переиспользование артефактов — архитектура

Статус: **предложение для согласования. Действующие workflows не изменяются до одобрения.**
База измерений: `main 4101fe3`, 20 последних прогонов `Quality gates` (15 pull_request, 5 push main).

## 0. Цель и границы

Цель: сократить время и стоимость GitHub Actions без ослабления качества и безопасности.

Границы:

- единственный обязательный gate сохраняется; он проверяет полноту проверок, а не доверяет им;
- QA-control и Coordinator не меняются. Их механизмы переиспользуются как есть: `changed-file` выбор набора suite, кэш по `PR identity + harness + suite + controller fingerprint`, доказательства прогона и защищённая выдача артефактов уже реализованы в GH154 (PR #160 в `unifiedops-qa-control`). Эта работа повторяет их принципы для продуктового CI и **не создаёт второй оркестратор**;
- никаких native runners, Preview и production изменений.

## 1. Измеренный базовый уровень

Агрегат по 20 прогонам (jobs и steps через REST API):

| Job | n | avg | p50 | max |
| --- | --- | --- | --- | --- |
| PostgreSQL 15 deployment and recovery | 20 | 291 s | 330 s | 352 s |
| Secrets, dependencies and container image | 20 | 107 s | 88 s | 392 s |
| release / Reproduce, scan and verify six builds | 20 | 97 s | 99 s | 117 s |
| Go, PostgreSQL and repository checks | 20 | 76 s | 77 s | 92 s |
| release / windows | 19 | 6 s | 6 s | 8 s |

**Стоимость прогона: в среднем 577 job-seconds (9,6 мин) вычислений при 297 s wall-clock.** За 20 прогонов — 11 543 job-seconds (192 мин). Критический путь задаёт `deployment`, а не самый «тяжёлый» job.

Самые дорогие шаги (среднее по 20 прогонам):

| Job / шаг | avg | max |
| --- | --- | --- |
| deployment: `postgres15-smoke.sh` | 148 s | 162 s |
| deployment: `pilot-smoke.sh upgrade` + `pilot-archive.sh` | 134 s | 173 s |
| security: `Build and scan the Control Plane image` | 69 s | 316 s |
| release: `Build twice from HEAD and compare` | 41 s | 49 s |
| quality: `make test-all` (изолированная PostgreSQL) | 37 s | 42 s |
| security: секреты и уязвимости исходников | 30 s | 62 s |
| release: сканирование бинарей и SBOM | 25 s | 32 s |
| quality: `setup-go` (restore модулей) | 17 s | 23 s |
| quality: `make vet test-smoke` | 10 s | 15 s |

Документационные PR: **3 из 15** PR-прогонов меняли только `docs/**`. Они стоили 626/613/843 job-seconds (350/340/392 s wall) — то есть 2 082 job-seconds, **18 % всей израсходованной работы**, при том что продукт не менялся.

Использование `concurrency` с `cancel-in-progress` уже работает: 2 прогона в выборке отменены, самый дешёвый прогон — 312 job-seconds / 78 s wall.

### Наблюдения, которые сами по себе дают ускорение

1. **`deployment` — узкое место и внутри него есть дублирование.** `pilot-archive.sh` внутри запускает `pilot-smoke.sh archive` **и** `pilot-smoke.sh upgrade`, хотя `upgrade` уже выполнен предыдущим шагом того же job. Один и тот же набор прогоняется дважды.
2. **Два независимых smoke-набора выполняются последовательно** в одном job (`postgres15-smoke` 148 s и pilot 134 s), хотя между ними нет зависимости.
3. **Docker-слой не кэшируется**: контрольный образ собирается заново в каждом прогоне (69 s, до 316 s при холодном pull). `buildx` cache отсутствует.
4. **Go build cache не кэшируется**: кэшируются только модули (`setup-go` 17–19 s в каждом job). Каталог `~/.cache/go-build` между прогонами теряется.
5. **`release` собирает бинарь дважды** — это осознанная проверка воспроизводимости, её трогать нельзя; но сканирование и SBOM можно переиспользовать как артефакты.

## 2. Граф зависимостей и матрица выбора проверок

Группы входов (glob) → обязательные проверки. Источник истины — один скрипт `.github/scripts/ci_selection.py`, чтобы CI и gate считали одно и то же.

| Группа | Пути | Какие проверки обязательны |
| --- | --- | --- |
| `docs` | `docs/**`, `memory-bank/**`, `*.md` (кроме `VERSION`), `QUICKSTART.md`, `TLS_*.md` | `docs-check` (ссылки, skills, gofmt/sh только на изменённых), `quality-gate` |
| `go-control-plane` | `control-plane-go/**` | `vet+build`, `test-short`, `test-all`, `security-vuln`, `security-image` |
| `go-agent` | `infra-agent-go/**` | `vet+build`, `test-short`, `test-all`, `windows-build` |
| `proto` | `**/api/proto/**`, `**/pkg/proto/**`, `**/*.pb.go` | `proto-check` + обе Go-группы |
| `deployment` | `go-deployment/**`, `**/configs/migrations/**`, `init-db.sql`, `tests/deployment/**`, `pki/**` | `postgres15-smoke`, `pilot-smoke`, `pilot-archive` |
| `runtime-entry` | `control-plane-go/cmd/**`, `control-plane-go/internal/database/**`, `control-plane-go/internal/api/**` | `deployment` (сервер должен подниматься на реальной схеме) |
| `packaging` | `scripts/release/**`, `**/Dockerfile*`, `VERSION`, `go.mod`, `go.sum` | `release-candidate`, `security-image` |
| `workflows` | `.github/**` | полный прогон (изменение самого CI не должно «выбирать» себе проверки) |
| `unmatched` | любой путь вне таблицы | **полный прогон** (fail-closed) |

Правила:

- Пересечение групп объединяется, а не заменяет: изменение `control-plane-go/internal/api/**` даёт и `go-control-plane`, и `runtime-entry`.
- Изменение документации не запускает сборки продукта: `docs` не пересекается с `go-*`, `deployment`, `packaging`.
- `.github/**` всегда включает полный режим — иначе можно ослабить CI через сам CI.
- Матрица и её версия хешируются; gate проверяет, что решение принято именно этой версией.

## 3. Что переиспользуется и что кэшируется

| Объект | Механизм | Ключ | Ограничения |
| --- | --- | --- | --- |
| Go модули | `setup-go` cache (уже есть) | `go.sum` обоих модулей | без изменений |
| Go build cache | `actions/cache` на `~/.cache/go-build` | `go-build-{os}-{go version}-{hash(go.mod,go.sum)}-{hash(сорцы)}` | восстановление из `main`/ветки; **никогда** не влияет на выбор проверок |
| Docker layers | `docker/build-push-action` + `cache-from/to: type=gha` | по Dockerfile + go.sum | базовые образы по digest |
| Control Plane image | один build на прогон, экспорт в артефакт | digest образа | сканируется и разворачивается **тот же** digest |
| Бинари | один build, артефакт с sha256 | `VERSION` + SHA | `release` продолжает собирать дважды для воспроизводимости |
| SBOM | артефакт от того же build | digest образа | не пересобирается |
| Установочный комплект | артефакт `pilot-archive` | SHA + хеши миграций | переиспользуется в `pilot-smoke`, без повторной упаковки |
| Результаты тестов | **только внутри одного SHA** | `(sha, selection digest, toolchain digest)` | между разными SHA не переиспользуются никогда |

Никакого кэша результатов тестов между разными коммитами: это позволило бы «зелёному» прогону скрыть регрессию. Кэш допустим для зависимостей и слоёв, потому что результат всё равно проверяется тестами в том же прогоне.

## 4. Передача артефактов

Внутри прогона — `upload-artifact`/`download-artifact`, всегда с проверкой sha256 из evidence. Между прогонами:

- **разрешено**: кэш зависимостей и слоёв; артефакты (бинарь, образ, SBOM, комплект) из прогона **того же SHA** в том же репозитории;
- **запрещено**: артефакты из fork-PR, из `pull_request_target`, из прогонов с другим `workflow_sha`, из «незавершённых» прогонов;
- выбор продуцента детерминирован: сначала прогон текущей попытки, затем успешный прогон того же SHA в `main`-контексте, иначе — полная пересборка.

Ветка `release.yml` остаётся единственным местом, где артефакт покидает CI для подписи; она не принимает артефакты из PR.

## 5. Verified evidence

Единый файл `ci-evidence.json` на прогон, публикуется как артефакт и проверяется gate:

```json
{
  "schema": 1,
  "repo": "artem-k-s/unifiedops",
  "event": "pull_request",
  "pr": 68,
  "head_sha": "<sha>",
  "base_sha": "<sha>",
  "merge_tree": "<git write-tree merged result>",
  "workflow_ref": "…/quality.yml@<ref>",
  "workflow_sha": "<sha файла workflow>",
  "selection": { "script_version": "<sha>", "mode": "incremental|full", "groups": ["docs"], "digest": "<sha256>" },
  "changed": [ { "path": "docs/x.md", "blob": "<sha1/256>" } ],
  "toolchain": { "go": "1.27.4", "protoc": "31.1", "postgres_image": "<digest>", "trivy_image": "<digest>", "actions": { "checkout": "<sha>" } },
  "jobs": [ { "name": "docs-check", "required": true, "result": "success", "started": "…", "duration_s": 12 } ],
  "artifacts": [ { "name": "control-plane-image", "sha256": "<digest>", "producer": "build", "reused_from": null } ],
  "attempt": 1,
  "evidence_sha256": "<sha256 канонического JSON без этого поля>"
}
```

Свойства:

- **привязка ко всем значимым входам**: SHA, дерево merge-результата, хеши изменённых blob, версия матрицы, версии инструментов, digest образов, SHA actions;
- **самопроверка**: `evidence_sha256` пересчитывается gate;
- **невозможность подмены прогона**: `workflow_sha` должен совпадать с workflow используемой ветки; evidence от другой версии CI не принимается;
- **переиспользование видно**: `reused_from` заполняется, gate требует, чтобы у переиспользованного артефакта совпал sha256 с заявленным;
- опционально (Фаза 6, требует `id-token: write` и возможностей аккаунта): `actions/attest-build-provenance`.

## 6. Единый Quality Gate

Один обязательный status check — `quality-gate` (branch protection переключается на него последним шагом внедрения).

```yaml
quality-gate:
  needs: [changes, docs, quality, security, deployment-postgres, deployment-pilot, build, release, windows]
  if: always()
  runs-on: ubuntu-24.04
  steps: [ скачать evidence, пересчитать digest, сверить с matrix, упасть при расхождении ]
```

Проверки gate:

1. `changes` завершился успешно; при его падении — только `mode=full` принимается.
2. Для каждой группы матрицы все обязательные job имеют `success`.
3. `skipped` допустим только если группа не входит в selection digest; иначе — провал.
4. `cancelled` — провал (кроме отменённого устаревшего прогона, который не является проверкой).
5. Каждый `reused_from` указывает на прогон с тем же SHA и `workflow_sha`, а sha256 артефакта совпадает.
6. `evidence_sha256` корректен, `selection.digest` корректен.
7. Неизвестный путь в `changed` → провал (значит матрица не покрыла вход).

## 7. Повтор только упавших jobs, отмена устаревших

- `concurrency` сохраняется: PR-группа `cancel-in-progress: true`; `main`, `release`, ночной полный прогон — `false`.
- Повтор: `.github/scripts/rerun_failed.sh` проверяет, что (а) HEAD не изменился, (б) evidence валиден, (в) падение классифицировано как инфраструктурное (таймаут, 5xx registry, сетевой pull) — и только затем вызывает `gh run rerun --failed`. Лимит — 2 попытки, каждая фиксируется в evidence (`attempt`).
- Падение тестов продукта автоматически не перезапускается: это сигнал, а не флап.
- Устаревшие прогоны отменяются уже сейчас; добавляется только отмена прогонов, чей SARIF/образ больше не нужен (nightly), чтобы не занимать очередь.

## 8. Освобождение документационных изменений

- `docs`-группа не запускает `quality-go`, `security-image`, `deployment-*`, `release`, `windows`.
- Остаются: проверка ссылок, `check-skills`, gofmt/bash-синтаксис на изменённых файлах, gate. Ожидаемо 20–30 s.
- Исключение: изменение `README`/документации, на которую ссылается сборка или тест (например, `docs/api/**` при изменении контракта), попадает в `go-control-plane` через явное правило — документ-контракт является входом проверки.

## 9. Безопасность переиспользования

| Угроза | Как исключается |
| --- | --- |
| Cache poisoning (битый/подменённый кэш зависимостей) | ключ включает хеши `go.mod`/`go.sum` и исходников; восстановление только из доверенных ref; тесты и хеши артефактов всё равно исполняются в прогоне; при сомнении — `mode=full` без кэша |
| Artifact substitution (подмена артефакта из другого прогона) | только тот же SHA + `workflow_sha`, сверка sha256 с evidence, запрет артефактов fork-PR и `pull_request_target` |
| Подмена evidence | `evidence_sha256`, привязка к `workflow_sha`, gate пересчитывает digest и сверяет с matrix-версией |
| Доверие к PR-артефактам | в `main`/`release` артефакты PR не принимаются; release требует `mode=full` прогон `main` |
| Обход матрицы через путь (`docs/../control-plane-go`) | нормализация путей, `git diff -z`, отказ на `..` и симлинки, `unmatched` → полный прогон |
| Ослабление CI через сам CI | `.github/**` → принудительный полный режим; gate читает matrix из workflow того же SHA |
| Утечка секретов в кэш | в кэш попадают только слои сборки и каталоги зависимостей; секреты не пишутся на диск (уже так) |
| TOCTOU между выбором и исполнением | job исполняют только то, что вывел `changes` в этом же прогоне; gate сверяет фактические результаты с selection digest |

## 10. Fail-closed, fallback, release gates, периодический полный CI

- Любая ошибка `changes`, неизвестный путь, недоступный кэш, отсутствующий артефакт, несовпадение digest → **полный прогон**, а не пропуск.
- `mode=full` — единственный режим, который принимается для релиза: перед тегом `release.yml` требует успешный полный прогон `main` на точном SHA (сейчас проверяется только успех `quality.yml`, добавляется `mode` и evidence).
- Ночной полный прогон `main` (расписание) и еженедельный `release-candidate` без кэшей-результатов: ловят дрейф, регрессии кэша и деградацию матрицы.
- Полный fallback всегда доступен вручную: `workflow_dispatch` с `force_full=true`.

## 11. Этапы внедрения и откат

| Фаза | Содержание | Ожидаемый эффект | Риск | Откат |
| --- | --- | --- | --- | --- |
| P0 | Только измерения: evidence-манифест и тайминги, без изменения состава проверок | 0 (проверка корректности evidence на полных прогонах) | низкий | удалить шаг evidence |
| P1 | Разделить `deployment` на два параллельных job (каждый со своим `COMPOSE_PROJECT_NAME`) + устранить дублирующий `upgrade` в `pilot-archive` | wall 297→~175 s | низкий | объединить jobs обратно |
| P2 | Go build cache + buildx cache | −60…80 job-seconds на прогон | низкий | убрать `cache-from/to` |
| P3 | Документационный быстрый путь | docs-only 361→~25 s | низкий | убрать `if` на группы |
| P4 | Матрица выбора + единый `quality-gate` | code PR 297→~180 s, docs −95 % | средний | вернуть старое условие, gate оставить |
| P5 | Переиспользование артефактов между job (образ/SBOM/комплект) | −35…50 s в deployment | средний | собирать в каждом job |
| P6 | Переиспользование между прогонами на неизменённом SHA + пайплайн повтора | −400 job-seconds на флап | средний | запретить `reused_from` |
| P7 | Release gates читают evidence, ночной полный прогон, аттестации | защита от дрейфа | низкий | вернуть проверку по URL прогона |

Обратная совместимость: весь выбор управляется переменной репозитория `CI_MODE` (`full` по умолчанию на время внедрения). `full` — текущее поведение байт-в-байт. Переключатель читается в одном месте; откат любой фазы = `CI_MODE=full` без изменения workflow.

## 12. Ожидаемое ускорение (по измеренному базовому уровню)

| Сценарий | Сейчас (wall / compute) | После | Экономия |
| --- | --- | --- | --- |
| docs-only PR (3 из 15) | 361 s / 694 job-s | ~25 s / ~30 job-s | **−93 % / −96 %** |
| code PR без deployment-входов | ~250 s / ~480 job-s | ~110 s / ~360 job-s | −56 % / −25 % |
| code PR с deployment | ~300 s / ~577 job-s | ~175 s / ~450 job-s | −42 % / −22 % |
| push в main | ~330 s / ~600 job-s | ~190 s / ~470 job-s | −42 % / −22 % |
| флап одного job | полный повтор 577 job-s | повтор ~120 job-s | −79 % |

Ожидаемо в среднем по смешанной нагрузке: **wall 297 → ~140–160 s (−47 %), compute 577 → ~390 job-s (−32 %)**, при сохранении полного покрытия: ночной полный прогон, полный режим для `.github/**`, полный режим для релиза и полный fallback при любом сомнении.

## 13. Что нужно от владельца

1. Согласование этапов P0–P7 и разрешение начать с P0 (только evidence, без изменения состава проверок).
2. Подтверждение, что `quality-gate` становится единственным обязательным check (branch protection меняется отдельным шагом).
3. Разрешение на ночной полный прогон `main` (использует квоту GitHub Actions).
4. Решение по `release.yml`: требовать `mode=full` для тега — это ужесточение, а не ослабление.

После согласования каждая фаза — отдельный PR с обратной совместимостью и собственным откатом; workflows до этого не меняются.
