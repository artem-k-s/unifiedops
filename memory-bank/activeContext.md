# Active Context — Current Working State

**2026-12-25 · PR #73 MERGED + BOARD ACTUALIZATION + N18 READY** — архитектурный PR #73 (`5f02d02`) прошёл Quality gates (run 51774594138, 5/5 success), переведён из Draft и смержен в `main` merge-коммитом `1f1e1c7`. Доска UnifiedOps — Product Roadmap актуализирована: 34 → 43 элемента, созданы #74–#82 (N13–N21), обновлены приоритеты #50/#52 → P0, #51/#55 → P1; #20 и #30 в `Paused` (FREEZE/дубль), #64 в `Blocked` с переносом рисков в #77 и #19. N18 (#74) подготовлена к исполнению: план ARCH-19 (артефакты, impact analysis, verified evidence, combined-tree, security gates, независимая проверка evidence, метрики) — workflows не изменялись. Фактическое состояние зафиксировано в `docs/PROJECT_BOARD_PLAN.md` §9 (PR правок документации открыт отдельно). E0 не запускался; шесть дефектов OPEN.

**2026-12-25 · FINAL ACCEPTANCE FIXES + ARCH-20 — DONE (документация)** — приняты решения по открытым вопросам: CUE DEFER, внешний движок DEFER, независимый архив аудита обязателен (S3 Object Lock — первый кандидат E0), Prometheus/Grafana/Loki сохранены для observability платформы, iTop — только ограниченный drill заменяемости GLPI, Benthos DEFER, Ansible + Semaphore UI как лёгкий исполнитель (AWX только при необходимости). ARCH-20 Repository First зафиксирован в baseline, AGENTS.md и .clinerules. Бюджет E0 приведён к ранее согласованным лимитам: ≤10 календарных дней, ≤300 runner minutes, 5–8 ИИ-дней (65 ч), 8–10 ч владельца, ≤3 потоков; добавлена проверка B-20 (архив аудита). План доски переработан: N18 P0 первым (расширяет PR #72), #50 P0, #64 остаётся открытой до подтверждённого переноса рисков, для #20 нужно отдельное подтверждение эквивалентности инвентаризации. TCO пересчитан. Независимое ревью исправлений: PASS WITH FIXES, все 5 замечаний устранены (бюджет E0 64 ч при 20 проверках и 280 runner minutes, ARCH-20 в AGENTS.md дополнен, факты PR #72 уточнены, BACKLOG приведён к плану, формула TCO согласована). Код, CI, Issues, Projects не изменялись; E0 не запускался; шесть дефектов OPEN.

**2026-12-25 · ARCHITECTURE BASELINE 2026-12 — APPROVED (документация)** — владелец утвердил вариант E (тонкое ядро + готовые компоненты). Зафиксировано в [docs/ARCHITECTURE_BASELINE.md](../docs/ARCHITECTURE_BASELINE.md) и [ADR-0016](decisions/ADR-0016-architecture-baseline.md); доказательная база — [docs/analysis/reuse-2026-12/](../docs/analysis/reuse-2026-12/). Подготовлены [план E0](../docs/E0_PLAN.md) и [план актуализации доски](../docs/PROJECT_BOARD_PLAN.md) (Issues/Projects не изменялись). Требования ARCH-19 внесены в AGENTS.md, .clinerules, REUSE_POLICY и E0. Код, CI и миграции не изменялись. Шесть дефектов безопасности остаются OPEN. E0 не запускался.

**2026-12-24 · Персистентность аудита 027 — DONE** — [реестр миграций](../docs/database/MIGRATION_REGISTRY.md): 027 переведён в MERGED. Владелец одобрил реализацию и разрешил документационный PR. Миграция `027_audit_persistence.sql` и связанные [ops и порядок обновления](../go-deployment/README.md#персистентность-аудита-027) влиты в main через [PR #64](https://github.com/artem-k-s/unifiedops/pull/64) как `5abc471` (схема) и `8d98425` (docs); [CI 51617318033](https://github.com/artem-k-s/unifiedops/actions/runs/51617318033) зелёный. Введены неизменяемые события audit v1 (`audit_events`, `audit_outbox`, триггер `enqueue_audit_event`), сняты внешние ключи `audit_log` и удалена функция `cleanup_old_audit_logs()`. Права роли приложения — колоночный `INSERT` без `SELECT`/`UPDATE`. Писателя и API чтения аудита в 027 нет: QA-01 Medium, QA-02 Low, QA-03 Low остаются открытыми. [ADR-0008](decisions/ADR-0008-audit-persistence.md). Номера 028 и 029 остаются зарезервированными; PR #12 → 029 не разблокирован, общего мигратора 028–029 нет.

**2026-12-14 · Координация PILOT-01 и PILOT-02** — [реестр миграций и редактор документов](../docs/database/MIGRATION_REGISTRY.md). `026_agent_credentials.sql` в main неизменяемая история. Номера 028 (PILOT-02) и 029 (PR #12) условно зарезервированы; SQL-миграции не созданы. PR #12 открыт, несливаем, содержит конфликтующий `026_service_restart_delivery.sql`; необходим отдельный rebase и проверка порядка миграций. Единственный редактор общего PLAN и Memory Bank — UnifiedOps | 00 через отдельный документационный PR. [Решение владельца](https://github.com/artem-k-s/unifiedops/issues/19#issuecomment-7703838810): Discovery PILOT-01 принят, только PILOT-01.1 Audit Foundation разрешён для реализации без изменений БД, REST, middleware и общих документов. **PILOT-02 A/B-R1 REVIEW:** Draft PR #36 `30125a2`, CI 49331059090 success, независимая приёмка и нативные испытания ожидаются. UO-0261 BLOCKED. Release и production deployment запрещены.

**2026-12-13 · UO-0260 · DONE** — [Issue #17](https://github.com/artem-k-s/unifiedops/issues/17) закрыта completed. [PR #34](https://github.com/artem-k-s/unifiedops/pull/34) принят и слит в main как `680a9f65c6709774570b79e04aa09ad6e42bbd30`; [post-merge CI 49073643900](https://github.com/artem-k-s/unifiedops/actions/runs/49073643900) прошёл 5/5. Восемь skills найдены Codex CLI, добавлен `make check-skills`. Автоматический выбор навыков и количественная экономия токенов не проверялись.

**UO-0259 · DONE** — [Issue #16](https://github.com/artem-k-s/unifiedops/issues/16), [выпуск и проверка](../docs/releases/README.md). Кандидат 0.1.0-rc.1. Проверка сборки и одноразовой подписи в CI. Модель [offline root 5 лет и signing subkey 1 год](../docs/releases/KEYS.md) утверждена. Проверяются отзывы, срок, повтор установки и явный откат. Windows smoke в Actions, журнал reserved → installed или failed, откат только на installed, локальный архив доказательств. UO-0261 блокирует ARM64 до нативного Pi 5 smoke из main на точном SHA. Церемония и публикация остаются у владельца. Автоматическая установка на агенты не включена.

**2026-12-12 · UO-0258 · DONE** — [Инструкция Pilot 0.1](../go-deployment/PILOT.md), [Issue #15](https://github.com/artem-k-s/unifiedops/issues/15). На изолированной PostgreSQL 15 проверены чистый запуск, ограничения роли, шифрование, восстановление и upgrade 025 → 026. В [PR #32](https://github.com/artem-k-s/unifiedops/pull/32) проверены сборка из архива, сквозной путь агента под unifiedops_app, возраст копии, общая блокировка и переход на ba8af50 и обратно. Владелец принял 9b537e1, PR #32 слит в main как 0a1cfe0, CI 3/3. Метаданные NAS моделировались. Риски перенесены в #18 и #29. Перед установкой нужны проверка реального удалённого тома, расписания и сети клиента и отдельное разрешение владельца.

**2026-12-12 · UO-0257 · DONE** — [Восемь пакетов и условия допуска](../docs/engineering-foundation/UO-0257.md). Повторно проверен PR #3. Проверены перевыпуск с тем же SPKI, истечение ключа на двух соединениях, предел gRPC 4 МиБ и маршрутизация прокси через тестовый транспорт. Согласованы и реализованы отзыв и ротация SPKI через PostgreSQL с аудитом и срок новых ключей по умолчанию 90 дней. Миграция 026 сохраняет прежние NULL до плановой замены. PR #31 слит в main, ba8af50.

**UO-0256, 2026-12-11** — [PR #5](https://github.com/artem-k-s/unifiedops/pull/5) основан на `main`. Для устранения находок Trivy обновлены `pgx/v5` до 5.9.0 и `golang.org/x/net` до 0.62.0 в обоих графах зависимостей. Security gate остаётся обязательной проверкой workflow.

**UO-0255, 2026-12-11** — [PR #4](https://github.com/artem-k-s/unifiedops/pull/4) слит в `main` как `6d85cb9`. [Приёмка на Pi 5](https://github.com/artem-k-s/unifiedops/actions/runs/48733724604) прошла для SHA `d4a2d58` под `uoci` с временной PostgreSQL 17.12. PostgreSQL 15 проверяется через Compose в GitHub-hosted CI. [Тест-план](../docs/development/TEST_PLAN.md)

**UO-0255, 2026-12-09** — сборка и проверки обоих Go-модулей через корневой Makefile. База `main` — `d0d9c09`, включает [PR #3](https://github.com/artem-k-s/unifiedops/pull/3). Для ревью см. [PLAN](../docs/engineering-foundation/PLAN.md) и [команды тестирования](../docs/development/TEST_PLAN.md).

Выполнены `make vet`, `make test-smoke`, `make proto-check`, `make test-integration` и `make test-coverage` с одноразовой PostgreSQL. `make check` и `make test-all` остановились на тесте Docker-инвентаризации агента, которому среда запрещает создать Unix-сокет. Остальные тесты агента прошли отдельным прогоном. Compose проверен через dry run, полный запуск сервиса ожидает Docker-стенда.

**UO-0257 P0, 2026-12-08** — пакет изоляции организаций и членства впоследствии слит в PR #3. База `main` — `77e73c3`. SQL использует tenant из сессии для организаций, членства и связанных путей Settings. Для продолжения читать [PLAN](../docs/engineering-foundation/PLAN.md) и [статус безопасности](SECURITY.md#uo-0257-tenant-isolation).

Проверки Control Plane прошли на Go 1.26.0 и PostgreSQL 15.20 с чистой схемой и тестовыми сертификатами. Команды `go test -count=1 -v ./tests/integration -run '^TestOrganizationTenantScope$'`, `go test -p 1 -count=1 ./...`, `go vet ./...` и `go build ./...` завершились с кодом 0. Docker и развёртывание production в этом пакете не проверялись.

На 7 декабря 2026 года контур инвентаризации и анализа уязвимостей готов к пилотным проверкам на стенде. Ядро этапов 1–2 работает, этап 3 частично реализован. Для промышленного выпуска остаются проверки этапа 0. [Этап и карта возможностей](../docs/FEATURES.md)

Рабочие коммиты инвентаризации отправляются в `codex/unifiedops-agent-inventory` на GitHub. Для каждого завершённого блока разработки обновляем документацию и Memory Bank в том же локальном коммите. [Правила разработки](../.clinerules)

**Чистое развёртывание UnifiedOps, 2026-12-07**

- Базовый Compose запускает PostgreSQL и Control Plane по HTTPS и mTLS. Мониторинг подключается отдельным файлом. Служебные порты по умолчанию слушают loopback. Набор совместимых имён БД и метрик сохранён. [Развёртывание](../go-deployment/README.md)
- OpenSSL выпускает PKI с SAN и отдельными клиентскими сертификатами. Контейнер Control Plane монтирует только три файла, нужные для HTTPS и mTLS. [TLS](../TLS_SETUP.md)
- Проверен путь от свежей БД до входа администратора, ключа организации и первого снимка одобренного агента. [Быстрый старт](../QUICKSTART.md)

**Повторная проверка запуска и восстановления, 2026-12-07**

- Тест регистрации агента получил минуту на весь сценарий с под-тестами инвентаризации, чтобы покрыть запуск с `-race`. Образ Control Plane собран с сертификатом облачной среды, переданным через BuildKit secret на этапе сборки. На одноразовой PostgreSQL проверены `/health` и форма входа по HTTPS. [План тестирования](../docs/development/TEST_PLAN.md#полный-go-прогон-с-postgresql)
- Веб-сессии используют форму `POST /login`. Старый JSON-маршрут входа завершён ответом `410 Gone`. Руководство запуска обновлено для TLS, ключей организаций и сборки пакета агента. [Быстрый старт](../QUICKSTART.md)
- Восстановление схемы `024` проверено с SBOM, исключением, отчётом Trivy хоста и новым событием инвентаризации. [Руководство](../docs/database/backup-restore.md)

**Свежесть наблюдений в каталоге, 2026-12-07**

- Фильтр **Observation** выбирает активы последнего снимка или прежние наблюдения, оставшиеся после частичного отчёта агента. Каталог показывает время наблюдения и метку для прежних снимков. [REST API](../docs/api/control-plane-rest-api.md#get-assets)

**Исправления Trivy, 2026-12-07**

- **Reported Fixes** объединяет открытые находки хостов и образов по пакету и версии исправления. Для хостов выдача требует совпадения отчёта с актуальной инвентаризацией. [Планирование исправлений](../docs/security/trivy-image-import.md#планирование-исправлений)

**Обновление и нагрузочная проверка, 2026-12-07**

- Проверены переход PostgreSQL с `012` на `024` с сохранением прежних данных и синтетический парк из 1000 агентов, включая 100 Docker-хостов. [Показатели и запуск теста](../docs/development/FLEET_PERFORMANCE.md)

**Отчёты Trivy для хостов, 2026-12-07**

- Импорт rootfs требует точного совпадения полного списка пакетов с текущим наблюдением агента. Alpine и Debian прошли сквозную проверку. В карточке хоста видны находки и сведения о свежести снимка. [Импорт отчёта хоста](../docs/security/trivy-host-import.md)

**Пакеты Alpine, 2026-12-07**

- Агент Linux читает установленную базу APK. На изолированном Alpine набор из 45 пакетов, полученный через mTLS и REST, совпал с именами, версиями и архитектурами из Trivy rootfs. [Инвентаризация хоста](../docs/agent/configuration.md#host-inventory)

**Временные исключения Trivy, 2026-12-07**

- Администратор tenant фиксирует срок и причину исключения конкретной находки. Открытые находки показываются первыми, а исходные счётчики серьёзности сохраняются. Истечение, отзыв и смена версии пакета меняют приоритет. [Руководство](../docs/security/trivy-image-import.md#временные-исключения-для-находок)

**Инвентаризация SNMPv3, 2026-12-07**

- Агент-шлюз получает сведения об одном явно настроенном устройстве и его портах по SNMPv3 authPriv. В каталоге доступны устройство и интерфейсы со стабильными UUID. Полный путь через mTLS проверен на изолированном PySNMP-устройстве. [Настройка SNMPv3](../docs/agent/configuration.md#snmpv3-device-inventory)

**Состав Docker-образов, 2026-12-07**

- В карточке образа доступна страница **View Software**. Она ищет компоненты, показывает лицензии и число совпадающих находок Trivy. [REST API](../docs/api/control-plane-rest-api.md#get-assetsassetidsoftware)

- Control Plane сверяет digest образа и сохраняет нормализованный состав из CycloneDX. Реальный документ Trivy 0.64.1 дал 50 компонентов в каталоге образа. [Импорт CycloneDX](../docs/security/trivy-image-import.md#состав-образа-в-cyclonedx)

**Карточка актива, 2026-12-07**

- Каталог открывает карточки активов с атрибутами, связанными объектами и временем наблюдения. При пропуске раздела в последнем снимке карточка указывает, что данные получены раньше. [REST API](../docs/api/control-plane-rest-api.md#get-assetsassetid)

**Инвентаризация VMware, 2026-12-07**

- Агент-шлюз читает явно настроенный vCenter через TLS и отправляет сведения о хостах ESXi и ВМ. Каталог показывает эти активы в пределах организации шлюза. Полный путь через mTLS проверен на симуляторе. [Настройка VMware](../docs/agent/configuration.md#vmware-vcenter-inventory)

**Каталог активов, 2026-12-07**

- **Assets** объединяет список активов доступных организаций. Фильтры поиска, типа, организации и агента используются в веб-интерфейсе и REST. [REST API](../docs/api/control-plane-rest-api.md#get-assets)

**Локальные интерфейсы в графе, 2026-12-07**

- Граф содержит отдельные активы `network_interface` и связи с хостом. Миграция `018` переносит актуальные наблюдения из имеющихся снимков. Проверены сохранение UUID и времени на повторном запуске и чтение реального снимка через HTTPS. [Схема графа](../docs/database/schema.md#inventory_assets-и-inventory_relationships)

**Обновление PostgreSQL, 2026-12-05**

- Поддерживаемые миграции находятся в `go-deployment/configs/migrations` и применяются через `psql`. Переход с версии `012` на `017` проверен на изолированной копии старой схемы с реальными запросами агента и веб-интерфейса. [Порядок обновления](../go-deployment/README.md#схема-postgresql-и-порядок-обновления)

**Резервное копирование, 2026-12-05**

- В изолированной PostgreSQL проверено восстановление графа, отчётов Trivy и триггеров из резервной копии. [Руководство](../docs/database/backup-restore.md)

**Защита Control Plane, 2026-12-05**

- На этом срезе исходный Compose требовал пароли PostgreSQL и Grafana из окружения. Control Plane читает пароль PostgreSQL через `PGPASSWORD`, а URL содержит адрес базы. [Настройка Compose](../go-deployment/README.md#1-build-and-start)

- Production требует TLS и mTLS. Добавлены точный список CORS, Secure-cookie по HTTPS, защита браузерных запросов от CSRF и ограничение входа. Выход использует `POST /logout`. [Настройки Control Plane](../docs/security/PRODUCTION-SECURITY.md#настройки-control-plane)
- API-ключи организаций хранятся в виде SHA-256. Списки и отзыв ограничены tenant, а секрет возвращается при выпуске. [Обновление БД](../go-deployment/README.md#upgrading-agent-api-key-storage)

- Первый администратор создаётся локальной командой с паролем на стандартном вводе. Миграция `017` отключает предустановленный аккаунт с неизменённым паролем. [Первичная настройка](../go-deployment/README.md#creating-the-first-administrator)

**Отчёты Trivy, 2026-12-05**

- Страница Image Security показывает покрытие и находки по выбранной организации. Проверены реальные данные Trivy и отказ при запросе чужой организации. [Сводка и приоритеты](../docs/security/trivy-image-import.md#сводка-и-приоритеты)

- Control Plane сверяет неизменяемую идентичность Docker-образа и импортирует нормализованные находки Trivy. Сквозная проверка реальным отчётом Trivy 0.64.1 прошла на изолированном образе. [Импорт отчёта](../docs/security/trivy-image-import.md)

- Сводка показывает покрытие сканами и приоритетные находки по серьёзности и наличию исправления. [Сводка и приоритеты](../docs/security/trivy-image-import.md#сводка-и-приоритеты)

**Граф активов, 2026-12-05**

- Из карточки агента доступен последний снимок со временем сбора, счётчиками компонентов и списком локальных интерфейсов. [Инвентаризация](../docs/api/control-plane-rest-api.md#get-agentsidinventory)

- Хосты, службы и установленные пакеты получают стабильные UUID и типизированные связи. REST выдаёт граф в пределах текущей области доступа агента. Миграция `013` строит граф из ранее сохранённых снимков. [Модель активов](decisions/ADR-0004-agent-asset-graph.md)
- Linux-агент с явно указанным локальным Docker-сокетом передаёт движок, контейнеры, образы и digest. Миграция `014` добавляет их в граф. [Настройка Docker-инвентаря](../docs/agent/configuration.md#docker-inventory-on-linux)

**Инвентаризация агента, 2026-12-04**

- Agent передаёт ОС, CPU и память по mTLS. Control Plane хранит последний снимок в PostgreSQL и выдаёт его через REST в пределах текущей области доступа агента. [Контракт REST](../docs/api/control-plane-rest-api.md#get-agentsidinventory)
- Агент добавляет к снимку службы Linux и Windows, установленные пакеты и сведения о локальных сетевых интерфейсах. [План тестирования](../docs/development/TEST_PLAN.md)

**Регистрация и heartbeat, 2026-12-04**

- Tenant и организация определяются по API-ключу организации, а ID агента привязывается к публичному ключу проверенного mTLS-сертификата. Для обновления существующей БД предусмотрена миграция `011`. [Настройка агента](../docs/agent/configuration.md#grpc-registration-and-heartbeat)

**Журнал аудита, 2026-12-04**

- Чистая БД и существующая БД после миграции `010` поддерживают один формат событий. Записи исторических журналов перенесены с сохранением UUID.
- Выдача журнала агента проверяет tenant и организацию. [План тестирования](../docs/development/TEST_PLAN.md)

**Тестирование на Windows 11, 2026-12-04**

- На Node.js 24 прошли 12 HTTP-проверок, включая cookie-сессию, чтение ресурсов по ID и ограничения tenant и организации. В Edge прошёл сценарий входа, фильтра организации и выхода. [Запуск из PowerShell](../docs/development/TESTING_WINDOWS_JS.md)
- Начальная схема содержит нужные колонки RBAC. Миграция `009` дважды применена к копии прежней схемы с сохранением тестовых записей. Go-тесты доступа к данным прошли на обеих схемах после обновления.
- mTLS-тесты входят в модуль Control Plane и проверяют транспорт через `ReportInventory`. [План тестирования](../docs/development/TEST_PLAN.md)

**Дата исходного снимка:** 2026-11-27

**Основание:** статический анализ переданного `ai-devops.zip`; исходный код не изменялся.

## 1. Текущий фокус
Подготовить репозиторий к дальнейшей разработке UnifiedOps:
1. зафиксировать baseline;
2. закрыть critical security blockers;
3. согласовать единую схему миграций;
4. укрепить границы Control Plane / Agent / Gateway / Providers;
5. затем добавлять Inventory и Security Analyzer.

## 2. Что обнаружено
- Git branch `master`; HEAD `fa34d8e` (`docs: add final master plan with complete architecture and roadmap`).
- Git remote в архиве не настроен.
- Go modules: `control-plane-go/` и `infra-agent-go/`; оба объявляют `go 1.26.0`.
- Control Plane: Go, Chi, pgx, REST, gRPC, HTML templates.
- Agent: Go, gRPC client, gopsutil, telemetry, discovery, command processor.
- PostgreSQL 15, Redis 7, Prometheus, Grafana, Loki, OTel Collector, Jaeger, Portainer в Compose.
- UI — server-rendered templates; Bootstrap/Alpine присутствуют.
- Есть protobuf contract и generated Go files.
- Есть unit/integration tests, но их успешный запуск в этом анализе не подтверждён.

## 3. Подтверждённые возможности (кодовое наличие, не production certification)
- Local login, bcrypt, PostgreSQL-backed sessions.
- Global roles и organization membership roles.
- Tenant/organization-aware flows для части users/agents/API keys.
- Agent registration/heartbeat через gRPC.
- REST/Web UI для users, organizations, API keys, agents, commands/services.
- Agent discovery базовой системной информации и служб.
- OTEL instrumentation/metrics paths.
- TLS config и mTLS option для gRPC.
- Docker Compose deployment и SQL init/migrations.

## 4. Критические риски
1. `infra-agent-go/internal/executor/executor.go`: произвольный shell через `sh -c` / PowerShell `-Command`.
2. `infra-agent-go/internal/commands/processor.go`: встроенный default API key fallback; REST использует `http.DefaultClient` без выделенной TLS/timeout policy.
3. `control-plane-go/internal/api/grpc/server.go`: registration назначает fixed default tenant и ищет агента по hostname без tenant scope.
4. gRPC server включает TLS/mTLS только при env flags; default config выключает их.
5. `control-plane-go/internal/auth/auth.go`: session cookie `Secure: false`.
6. `control-plane-go/cmd/server/main.go`: CORS `AllowedOrigins: ["*"]`.
7. Compose содержит inline credentials/placeholders, mutable `latest` tags, опубликованные порты и Portainer с Docker socket.
8. Архив содержит `.env`, private PEM keys и executable binaries. Эти локальные файлы не были в Git tracked-file list, но попали в ZIP.
9. Документация противоречит коду по статусу security/tests/HEAD.
10. Два каталога миграций плюс `init-db.sql`; canonical migration path не определён.

Подробности: `docs/PROJECT_AUDIT_2026-11-27.md`, `SECURITY.md`.

## 5. Ограничения проверки
- Deployment не запускался.
- Тесты не запускались: доступная версия Go в анализирующем окружении — 1.23.2, а `go.mod` требует 1.26.0.
- Не проверялись происхождение и факт использования секретов/ключей.
- Не проводился динамический pentest.
- Production readiness не подтверждена.

## 6. Ближайшая задача
**Phase 0 — Security & Repository Baseline.**
Проверить/ротировать реальные секреты из архива; очистить export; убрать default key; заблокировать arbitrary command execution; исправить agent identity/tenant binding и gRPC authz; исправить TLS/session/CORS; выбрать canonical migrations; запустить тесты на Go 1.26+.

Не начинать AI remediation и расширение remote execution до закрытия critical execution/authentication risks.
