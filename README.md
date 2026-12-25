# UnifiedOps

**On-Premise Infrastructure Operations & Security Platform for SMB**

[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.26%2B-blue.svg)](https://go.dev/)
UnifiedOps — платформа для управления on-premise инфраструктурой малого и среднего бизнеса. В рабочей ветке доступны каталог активов, агентская инвентаризация и импорт отчётов Trivy. [Этап проекта и карта возможностей](docs/FEATURES.md)
[Работа с Codex](docs/engineering-foundation/CODEX.md) · [Правила проекта](AGENTS.md) · Проверка навыков через `make check-skills`.


Для доступа через прокси Grafana, Jaeger, Prometheus и Portainer нужна глобальная роль `admin`. На открытом gRPC-соединении регистрация, heartbeat и inventory прекращают принимать истёкшую цепочку сертификатов. Новые ключи организации по умолчанию действуют 90 дней. Для индивидуального отзыва и ротации сертификатов примените миграцию 026. [Инструкция и ограничения Pilot 0.1](docs/engineering-foundation/UO-0257.md)

Перед установкой или обновлением проверьте [подпись, версию и SHA выпуска](docs/releases/README.md). [История изменений](CHANGELOG.md). Автообновление агентов отключено. См. [ключи выпуска и защиту от повторной установки](docs/releases/KEYS.md).

[Инвентаризация агента](docs/agent/inventory-limits.md) описывает лимиты сбора, диагностику повторных пропусков секций и сохранение активов при неполном отчёте.

## 🧭 Архитектура 2027 (TO-BE)

Направление развития: **Reuse First → Integration First → Build Last**. UnifiedOps — интеграционная и управляющая
платформа: собственное ядро (компании, права, аудит, реестр активов, реестр провайдеров) плюс зрелые open-source
продукты через их API, плюс общие инфраструктурные сервисы (Shared Infrastructure Services).

- [Архитектурный обзор](docs/architecture/01-overview.md)
- [Провайдеры и заменяемость](docs/architecture/PROVIDERS.md)
- [Общие инфраструктурные сервисы](docs/architecture/SHARED_INFRASTRUCTURE.md)
- [Профили установки](docs/architecture/INSTALL_PROFILES.md) · [Матрица совместимости](docs/COMPATIBILITY_MATRIX.md)
- [Политика переиспользования](docs/REUSE_POLICY.md) · [Лицензионная политика](docs/LICENSE_POLICY.md)
- [Архитектура ИИ](docs/ARCHITECTURE_AI.md) · [Документация организаций](docs/DOCUMENTATION_MODEL.md)
- [Дорожная карта 2027](docs/ROADMAP_V2.md) · [Карта статусов документов](docs/STATUS_MAP.md)

## Развёртывание

Для первого клиента используйте [установку Pilot 0.1](go-deployment/PILOT.md) с отдельным Compose, закрытой PostgreSQL 15, файловыми секретами, зашифрованными копиями на удалённом томе и проверкой миграции 026.

[Быстрый старт](QUICKSTART.md) проводит через подготовку сертификатов, запуск PostgreSQL и Control Plane, создание администратора и подключение первого агента. [Руководство по развёртыванию](go-deployment/README.md) описывает диагностику, дополнительный мониторинг и порядок обновления существующей базы.

## 📚 Документация

### Общая
- [Текущий этап и карта возможностей](docs/FEATURES.md) — статус каждой функции и номера для выбора приоритетов
- [Project Brief](memory-bank/projectbrief.md) — видение проекта
- [Product Context](memory-bank/productContext.md) — целевая аудитория
- [Tech Context](memory-bank/techContext.md) — технический стек
- [Roadmap](memory-bank/ROADMAP.md) — план развития

### Security
- [Phase 0 Complete](docs/PHASE0_COMPLETE.md) — достигнутые результаты
- [Security Audit](docs/SECURITY_AUDIT_PHASE0.md) — audit report
- [Security Blockers](docs/SECURITY_BLOCKERS.md) — почему features заблокированы
- [Secret Rotation](docs/SECRET_ROTATION_GUIDE.md) — процедуры ротации

### Development
- [Запуск JavaScript-тестов в Windows 11](docs/development/TESTING_WINDOWS_JS.md)
- [План покрытия и правила написания тестов](docs/development/TEST_PLAN.md)
- [Implementation Baseline](docs/architecture/IMPLEMENTATION_BASELINE.md)
- [System Patterns](memory-bank/systemPatterns.md)
- [ADR Index](memory-bank/decisions/)

---

## 🔒 Безопасность

### Phase 0 — Security Baseline ✅

**Критические fixes:**
- ❌ Arbitrary command execution → ✅ BLOCKED
- ❌ Default API key → ✅ REMOVED (requires explicit config)
- ✅ mTLS working (TLS 1.3 + client certificates)
- ✅ Command processor disabled until typed operations ready
- ✅ Agent registration with proper organization binding

**Verification:**
- Windows Agent: ✅ Tested
- Linux Agent: ✅ Tested
- Command blocking: ✅ Verified via UI

**Security audit:** [docs/SECURITY_AUDIT_PHASE0.md](docs/SECURITY_AUDIT_PHASE0.md)

### Reporting Security Issues

**НЕ создавайте публичные GitHub issues для security vulnerabilities.**

---

## 🛠️ Development

Из корня репозитория с Go 1.26+, GNU Make, Bash и OpenSSL:

```bash
make check       # go vet и быстрые тесты обоих Go-модулей
make build       # bin/control-plane и bin/infra-agent
make test-smoke  # справка CLI агента и gRPC/mTLS Control Plane
make test-all    # полный прогон с одноразовой PostgreSQL
```

Для полного прогона нужен Docker Compose или `TEST_DATABASE_URL` одноразовой PostgreSQL. [Команды тестирования и генерации protobuf](docs/development/TEST_PLAN.md#go-тесты-при-изменениях-сервера-или-агента)

На выделенном Raspberry Pi 5 ручной workflow **Pi 5 ARM64 validation** проверяет утверждённый коммит с временной PostgreSQL 17 под пользователем `uoci`. Проверки production-совместимости PostgreSQL 15 выполняются отдельно через Compose в GitHub-hosted CI. [Порядок запуска и артефакты](docs/development/TEST_PLAN.md#ручная-arm64-приёмка-на-pi-5)

---

## 🤝 Contributing

1. Прочитайте [.clinerules](.clinerules) — правила разработки
2. Следуйте [System Patterns](memory-bank/systemPatterns.md)
3. Добавляйте тесты для новой функциональности
4. Обновляйте Memory Bank после значимых изменений

---

## 📄 License

Apache License 2.0 — см. [LICENSE](LICENSE)

---

## 📊 Project Status

**Phase:** Phase 0 ✅ → Phase 1 (starting)  
**Security:** Baseline established  
**Docs:** 50+ documentation files  
**Target:** Production-ready Q1 2027

---

**⭐ Star this repo if you find it useful!**

## Утверждённый архитектурный baseline (2026-12)

Архитектурное направление утверждено владельцем: вариант E — тонкое ядро + готовые Open Source компоненты.
Существующее Go-ядро сохраняется; очередь и периодические задания — River на PostgreSQL; обязательный integration
engine на V1 не вводится; жизненный цикл — Docker Compose + Ansible; GLPI — Service Desk/ITAM, NetBox — сеть/IPAM/DCIM;
идентичность — Keycloak/OIDC с MFA; ИИ — LiteLLM с локальными и внешними моделями (v1 — read-only).

- [Архитектурный baseline и утверждённые решения](docs/ARCHITECTURE_BASELINE.md)
- [ADR-0016](memory-bank/decisions/ADR-0016-architecture-baseline.md)
- [План E0](docs/E0_PLAN.md) · [План актуализации доски](docs/PROJECT_BOARD_PLAN.md)
- [Доказательная база анализа переиспользования](docs/analysis/reuse-2026-12/)

Шесть подтверждённых дефектов безопасности остаются OPEN: [SECURITY_BLOCKERS.md](docs/SECURITY_BLOCKERS.md).