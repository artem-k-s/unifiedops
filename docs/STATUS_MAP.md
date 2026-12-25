# Карта статусов документов

- status: TO-BE (навигационный документ)
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: architecture

Единый источник сведений о том, какой документ актуален, а какой историчен. Правило: **один источник истины на тему**.
Статусы: `TO-BE` — целевая архитектура; `AS-IS` — фактическое состояние; `historical` — сохранено как история;
`mixed` — исторический текст + TO-BE блок в начале.

## 1. Актуальные (TO-BE)

| Документ | Тема |
|---|---|
| [architecture/01-overview.md](architecture/01-overview.md) | архитектурный обзор: слои, принципы, потоки, ссылки |
| [architecture/PROVIDERS.md](architecture/PROVIDERS.md) | контракты, capabilities, `provider_ref`, замена провайдера |
| [architecture/SHARED_INFRASTRUCTURE.md](architecture/SHARED_INFRASTRUCTURE.md) | общие инфраструктурные сервисы, изоляция PG/Redis, S3 |
| [architecture/INSTALL_PROFILES.md](architecture/INSTALL_PROFILES.md) | модульные профили, Core-only, Shared/Dedicated/Connected |
| [COMPATIBILITY_MATRIX.md](COMPATIBILITY_MATRIX.md) | совместимость продуктов и версий, статусы PROPOSED (E0) |
| [REUSE_POLICY.md](REUSE_POLICY.md) | обязательный чек-лист Reuse First |
| [LICENSE_POLICY.md](LICENSE_POLICY.md) | классы лицензий, модели поставки, гейт в CI |
| [ARCHITECTURE_AI.md](ARCHITECTURE_AI.md) | режимы ИИ, шлюз, runtime, безопасность |
| [DOCUMENTATION_MODEL.md](DOCUMENTATION_MODEL.md) | автодокументация организаций |
| [ROADMAP_V2.md](ROADMAP_V2.md) | этапы M0–M3, модель трудозатрат, критерии допуска |
| [BACKLOG_RECONCILIATION.md](BACKLOG_RECONCILIATION.md) | классификация backlog относительно архитектуры (не изменяет Issues/Projects) |
| [architecture/04-security.md](architecture/04-security.md) | модель безопасности (TO-BE блок + исторический AS-IS) |
| [memory-bank/decisions/ADR-0009…0016](../memory-bank/decisions/) | провайдеры, реестр активов, OIDC, ИИ, документация, dogfooding, SIS |

| [LATEST_STABLE_POLICY.md](LATEST_STABLE_POLICY.md) | Latest Stable First: правила, область, статусы, автоматизация, порядок обновлений |
| [ARCHITECTURE_BASELINE.md](ARCHITECTURE_BASELINE.md) | утверждённый baseline 2026-12: решения D-01…D-20, уточнения, открытые вопросы, гейты |
| [E0_EXECUTION.md](E0_EXECUTION.md) | исполнение E0 в облачных runners: реестр проверок, evidence, бюджет |
| [E0_PLAN.md](E0_PLAN.md) | план практического подтверждения: гипотезы, PASS/FAIL, бюджет, артефакты |
| [PROJECT_BOARD_PLAN.md](PROJECT_BOARD_PLAN.md) | план актуализации доски (не применяется без разрешения) |
| [analysis/reuse-2026-12/](analysis/reuse-2026-12/) | доказательная база анализа переиспользования (исследование, не решение) |
| [development/CI_IMPLEMENTATION.md](development/CI_IMPLEMENTATION.md) | Инкрементальный CI и Verified Evidence (ARCH-19): классификация, уровни, evidence, Quality Gate |
## 2. Смешанные (исторический текст + TO-BE)

| Документ | Что добавлено |
|---|---|
| [architecture/03-data-flow.md](architecture/03-data-flow.md) | раздел «Потоки TO-BE» |
| [security/PRODUCTION-SECURITY.md](security/PRODUCTION-SECURITY.md) | TO-BE требования к доверию и SIS |
| [SECURITY_BLOCKERS.md](SECURITY_BLOCKERS.md) | перечень 6 открытых дефектов (актуален) |

## 3. Исторические (не являются планом)

| Документ | Причина |
|---|---|
| [architecture/02-components.md](architecture/02-components.md) | описывает AS-IS компонентов, часть выводится из эксплуатации |
| [ROADMAP.md](ROADMAP.md) | историческая дорожная карта от 2024-12-11; преемник — ROADMAP_V2 |
| [FEATURES.md](FEATURES.md) | срез на 2026-12-07 по устаревшей ветке |
| [PROJECT_AUDIT_2026-11-27.md](PROJECT_AUDIT_2026-11-27.md) | исторический аудит |
| [PHASE0_CHECKPOINT1.md](PHASE0_CHECKPOINT1.md), [PHASE0_CHECKPOINT2.md](PHASE0_CHECKPOINT2.md) | исторические чекпоинты |
| [PHASE0_COMPLETE.md](PHASE0_COMPLETE.md), [PHASE0_SUMMARY.md](PHASE0_SUMMARY.md) | исторические итоги |
| [PHASE0_TESTING_SESSION.md](PHASE0_TESTING_SESSION.md) | исторический журнал |
| [../SECURITY_AUDIT.md](../SECURITY_AUDIT.md) | без даты и SHA; не отражает код на `9a83b5e` |
| `docs/audit/UNIFIEDOPS_COMPREHENSIVE_AUDIT.md` (ветка `docs/comprehensive-audit-20261225`) | сохраняется как история; в основной ветке файла нет |

## 4. Требуют обновления после E0

| Документ | Что обновить |
|---|---|
| [COMPATIBILITY_MATRIX.md](COMPATIBILITY_MATRIX.md) | заменить `PROPOSED (E0)` на подтверждённые факты |
| [architecture/SHARED_INFRASTRUCTURE.md](architecture/SHARED_INFRASTRUCTURE.md) | подтвердить совместимость продуктов с общими сервисами |
| [architecture/PROVIDERS.md](architecture/PROVIDERS.md) | подтвердить контракты и capabilities по фактическим API |
| [database/schema.md](database/schema.md) | добавить `provider_ref`, реестр провайдеров, реестр активов |
| [api/control-plane-rest-api.md](api/control-plane-rest-api.md) | новые маршруты провайдеров/активов/инцидентов |
