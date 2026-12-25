# Профили установки и размещения

- status: TO-BE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: architecture

## 1. Базовое правило

Профиль — это **набор управляемых компонентов** (managed). Любой компонент, кроме ядра, может быть **провайдером**:
внешним (Connected) или общим (Shared), а не обязательно установленным нами. Инфраструктурные компоненты, общие
для нескольких продуктов (PostgreSQL, MariaDB, Valkey, Keycloak/OIDC, S3, прокси, PKI, телеметрия, AI Gateway),
выносятся в **Shared Infrastructure Services (SIS)** — см. [SHARED_INFRASTRUCTURE.md](SHARED_INFRASTRUCTURE.md).
Core-only — профиль по умолчанию для клиентов, у которых уже есть инфраструктура.

Kubernetes не является обязательной зависимостью ядра ни в одном профиле.

## 2. Модули

| Модуль | Managed-состав | Connected-вариант | Ресурсы (оценка; **PROPOSED (E0)**) |
|---|---|---|---|
| **Core** (всегда) | UnifiedOps Core + PostgreSQL (или общий PG) | — | 1–2 vCPU / 2 ГБ |
| RMM | MeshCentral | существующий MeshCentral | +0,3–0,5 ГБ |
| Service Desk / CMDB | GLPI (+MariaDB при Shared) | существующий GLPI/iTop | +1–2 ГБ |
| Monitoring | Zabbix (+агенты) | существующий Zabbix/VM | +1–2 ГБ |
| Security | Wazuh (+Trivy, step-ca, OpenBao) | существующий Wazuh/Trivy | +4–8 ГБ |
| Automation | AWX **или** Semaphore + Ansible | существующий AWX/Salt | +2–4 ГБ |
| AI | LiteLLM + (Ollama/vLLM) + Presidio | внешний API | +8–32 ГБ (локальный) |
| Docs | MkDocs (в git) | BookStack | <0,2 ГБ |
| HA | 2–3× Core + реплика PG + LB | существующий LB | 3×(2–4 vCPU) |

Уточнение утверждённого baseline (2026-12): **Caddy, OpenBao, step-ca, Keycloak — опциональные модули SIS**, а не
обязательные процессы ядра; для минимального профиля допустимы внешний OIDC-провайдер клиента и файловые секреты.
Очередь и периодические задания работают внутри ядра (River на PostgreSQL) и нового процесса не добавляют.
Собственный RMM, терминал, Service Desk, SIEM, сканер и CMDB в поставку не входят — это провайдеры по профилю.
См. [../ARCHITECTURE_BASELINE.md](../ARCHITECTURE_BASELINE.md).

## 3. Профили поставки

| Профиль | Состав | Назначение |
|---|---|---|
| **Core-only** | Core; все продукты — Connected/Shared | клиент с готовой инфраструктурой; минимальные требования |
| **Minimal** | Core + RMM + Service Desk | 1–2 компании, до 30 устройств, в т.ч. ARM64 |
| **Standard** | Minimal + Monitoring (+backup-контроль) | MSP, 100–300 устройств |
| **Security** | Standard + Wazuh + Trivy + step-ca + OpenBao | требования ИБ, 300–500 |
| **Automation** | Standard + AWX/Ansible (+Salt при необходимости) | массовые операции и патчи |
| **AI-Local / AI-External / AI-Hybrid** | Core + LiteLLM + (Ollama/vLLM) + Presidio | закрытый контур / экономия / баланс |
| **Enterprise / HA** | 2–3× Core + реплика PG + LB | высокая доступность (по требованиям RPO/RTO, не по числу устройств) |

Профили комбинируются: модули добавляются к Core независимо.

## 4. Варианты размещения

- **Shared** — общие инфраструктурные сервисы, SIS (см. [SHARED_INFRASTRUCTURE.md](SHARED_INFRASTRUCTURE.md)).
- **Dedicated** — отдельные экземпляры продукта (нагрузка, ИБ, несовместимость версий, отдельные RPO/RTO).
- **Connected** — существующая инфраструктура клиента.

Переход между вариантами выполняется конфигурацией и реконсиляцией, без изменения бизнес-логики UnifiedOps.

## 5. Ограничения

- HA определяется требованиями доступности, RPO/RTO и нагрузкой; числовой порог по устройствам не является
  единственным критерием.
- Ресурсы в таблице — предварительные оценки; измеряются в E0 и уточняются после пилота.
- Поддержка ARM64 обязательна для Core-only/Minimal; для остальных модулей — проверяется отдельно.
