# Архитектурный обзор UnifiedOps (TO-BE, strategy-2027)

- status: TO-BE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: architecture

> Предыдущая версия этого документа описывала архитектуру (SaltStack, GLPI-агенты, Redis, AI-plane), которой в коде
> нет. Она заменена настоящим описанием; исходный текст доступен в истории git.

## 1. Что такое UnifiedOps

UnifiedOps — модульная интеграционная и управляющая платформа для SMB и MSP: единая модель компаний, активов,
инцидентов и действий; исполнение делегируется зрелым open-source продуктам; ценность — в связях, оркестрации,
безопасности и едином окне.

**Принцип:** Reuse First → Integration First → Build Last (`docs/REUSE_POLICY.md`).

## 2. Слои

| Слой | Состав | Кто владеет данными |
|---|---|---|
| **Core** (собственная разработка) | tenancy + RBAC + аудит; реестр провайдеров и capabilities; реестр активов и реконсиляция; инциденты и действия; автодокументация; AI Policy Gateway; Web UI | организации, политики, права, внутренние ID, связи, аудит |
| **Adapters** | по одному пакету на продукт в приоритетных областях | — |
| **Providers** | MeshCentral, Zabbix, GLPI, Wazuh, Trivy, Restic/Kopia, osquery/Fleet | устройства, метрики, заявки, события, находки, бэкапы |
| **Shared Infrastructure Services** | PostgreSQL, MariaDB, Valkey, Keycloak/OIDC, OpenBao, S3, прокси, PKI, OTel/VM/Loki, LiteLLM | инфраструктурные данные каждого продукта |
| **Automation** | Ansible + AWX/Semaphore | исполнение операций |

## 3. Ключевые принципы

1. Провайдеры заменяемы: минимальные контракты, capabilities, несколько экземпляров, маршрутизация (`docs/architecture/PROVIDERS.md`).
2. Внутренние идентификаторы первичны; внешние — только `provider_ref` (ADR-0010).
3. Данные продуктов не копируются в UnifiedOps; чтение — по API с TTL и признаком свежести.
4. Общая инфраструктура по умолчанию, выделенная — по обоснованию (ADR-0015, `docs/architecture/SHARED_INFRASTRUCTURE.md`).
5. OIDC — стандарт идентификации, Keycloak — рекомендованный и заменяемый IdP, MFA обязательна (ADR-0011).
6. ИИ — обязательное направление, но необязательная зависимость; v1 — read-only (ADR-0012).
7. Автодокументация организаций и самоуправление платформы — обязательные направления (ADR-0013, ADR-0014).
8. Kubernetes не требуется ядру; профили — модульные (`docs/architecture/INSTALL_PROFILES.md`).

9. **Latest Stable First** — последняя официальная стабильная версия для всех компонентов; «последний тег GitHub»
   стабильность не подтверждает; превью-теги и `latest` запрещены в поставке (`docs/LATEST_STABLE_POLICY.md`,
   реестр — `docs/COMPATIBILITY_MATRIX.md`).

10. **Утверждённый baseline 2026-12** — вариант E (тонкое ядро + готовые компоненты + декларативная упаковка):
    существующее Go-ядро сохраняется; очередь и периодические задания — River на PostgreSQL (без отдельного брокера);
    обязательный integration engine на V1 не вводится; жизненный цикл — Compose + Ansible; GLPI — Service Desk/ITAM,
    NetBox — сеть/IPAM/DCIM; UI улучшается постепенно без смены фреймворка. Решения и обязательные уточнения —
    [../ARCHITECTURE_BASELINE.md](../ARCHITECTURE_BASELINE.md), ADR-0016.

## 4. Потоки

```
Пользователь → UI/API (Core) → проверка прав/изоляции → провайдер (API/SDK/CLI/MCP) → результат → аудит
Агент (bootstrap/policy) → установка/обновление оригинальных агентов (Ansible/AWX или локально)
Сигнал провайдера → инцидент → тикет (Service Desk) → действие (RMM/Automation) → проверка → документация → аудит
Метрики/логи → OTel/VM → чтение по запросу (не копируются в БД UnifiedOps)
```

## 5. Изоляция и безопасность (кратко)

- Двойная изоляция: scope в UnifiedOps + нативный scope продукта; при сомнении в модели доступа — отдельный
  экземпляр на организацию.
- Аудит append-only; MFA и step-up; секреты только в файлах/OpenBao; mTLS/PKI; подписанные релизы; SBOM.
- Подтверждённые дефекты текущей реализации остаются открытыми до исправления (`docs/SECURITY_BLOCKERS.md`).

## 6. Документы

| Тема | Документ |
|---|---|
| Провайдеры и контракты | `docs/architecture/PROVIDERS.md` |
| Общая инфраструктура | `docs/architecture/SHARED_INFRASTRUCTURE.md` |
| Профили установки | `docs/architecture/INSTALL_PROFILES.md` |
| Совместимость версий | `docs/COMPATIBILITY_MATRIX.md` |
| Политика переиспользования | `docs/REUSE_POLICY.md` |
| Лицензии | `docs/LICENSE_POLICY.md` |
| ИИ | `docs/ARCHITECTURE_AI.md` |
| Документация организаций | `docs/DOCUMENTATION_MODEL.md` |
| Потоки данных | `docs/architecture/03-data-flow.md` |
| Безопасность | `docs/architecture/04-security.md` |
| Решения | `memory-bank/decisions/ADR-0009…0015` |
