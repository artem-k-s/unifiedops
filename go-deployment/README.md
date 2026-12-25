# Развёртывание UnifiedOps

Для первого клиента используйте [установку Pilot 0.1](PILOT.md) с отдельным Compose, закрытой PostgreSQL 15, файловыми секретами, зашифрованными копиями на удалённом томе и проверкой миграции 026.

## 1. Build and Start

Для новой установки пройдите [быстрый старт](../QUICKSTART.md). Основной Compose запускает PostgreSQL и Control Plane. Веб-интерфейс и gRPC по умолчанию доступны с компьютера, на котором работает Docker. Для доступа из локальной сети задайте `UNIFIEDOPS_BIND_ADDRESS` и проверьте SAN сертификата. PostgreSQL публикуется только на loopback.

Примеры в этом руководстве выполняются из корня репозитория. При запуске из другого каталога укажите `--env-file` с путём к настройкам и путь к Compose-файлу. Для существующей установки используйте прежнее имя Compose-проекта, чтобы подключить действующий том PostgreSQL. Имена базы и роли `aidevops` сохранены для совместимости. `UNIFIEDOPS_DB_PASSWORD` должен совпадать с паролем этой роли. Изменение переменной не меняет пароль в существующей базе. Для ротации используйте `\password aidevops` в psql, затем обновите настройки и пересоздайте PostgreSQL и Control Plane.

## Мониторинг

Добавьте `UNIFIEDOPS_GRAFANA_PASSWORD` с отдельным паролем в `.env`. Запустите дополнительный стек командой:

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml \
  -f go-deployment/docker-compose.monitoring.yml up -d --build --wait
```

Prometheus доступен на `http://localhost:9091`, Grafana на `http://localhost:3001`, Jaeger на `http://localhost:16686`. Grafana получает источники Prometheus, Jaeger и Loki из файлов конфигурации. Первичный пароль пользователя Grafana `admin` применяется при создании её тома. Для метрик агента на той же машине замените `-enable-otel=false` на `-enable-otel=true -otlp localhost:4317`. Метрика для проверки в Prometheus — `aidevops_system_cpu_usage_percent`. Имя метрики сохранено для существующих запросов. Имена сервисов в Jaeger для новых трасс — `unifiedops-control-plane` и `unifiedops-agent`.

Если при обновлении прежнего развёртывания остались контейнеры Redis или Portainer, проверьте их через `docker compose ps -a`. При выводе из эксплуатации остановите конкретные старые контейнеры, предварительно сверив их имена и назначение. Данные прежней установки могут находиться в их томах.

## Диагностика

| Проверка | Как действовать |
| --- | --- |
| Compose требует пароль | Заполните `UNIFIEDOPS_DB_PASSWORD` в `.env` и проверьте `docker compose --env-file .env -f go-deployment/docker-compose.yml config --quiet`. Для мониторинга заполните также `UNIFIEDOPS_GRAFANA_PASSWORD`. |
| Ошибка сборки `x509: certificate signed by unknown authority` при скачивании зависимостей | Передайте полный доверенный CA bundle среды через сборочный файл ниже. Проверка TLS остаётся включённой. |
| PostgreSQL не готова | Проверьте `docker compose --env-file .env -f go-deployment/docker-compose.yml logs --tail 100 postgres`. На свежем томе образ загружает схему сам. Если старый запуск прервал инициализацию или нужен переход схемы, проверьте состояние базы и используйте раздел обновления или новый отдельный том для теста. |
| Control Plane не запускается | Проверьте его логи и пути к трём TLS-файлам. Для своей PKI укажите абсолютный `UNIFIEDOPS_PKI_DIR`. При занятом порте задайте другой `UNIFIEDOPS_HTTP_PORT` или `UNIFIEDOPS_GRPC_PORT`. |
| `curl` или агент не доверяет серверу | Проверьте CA установки и наличие используемого DNS-имени или IP в SAN. [Настройка TLS](../TLS_SETUP.md) |
| Агент не регистрируется | Укажите адрес gRPC с портом, включите mTLS, передайте свой клиентский сертификат и действующий ключ организации. После одобрения агента перезапустите его для немедленного снимка. |
| Вход отклонён | Для свежей установки выполните `bootstrap-admin`. В браузере откройте `/login` по HTTPS, доверенному этому браузеру. |

Сборка через корпоративный или облачный прокси, если обычный запуск не доверяет его CA:

```bash
export UNIFIEDOPS_BUILD_CA_FILE=/absolute/path/to/combined-ca-bundle.pem
docker compose --env-file .env -f go-deployment/docker-compose.yml \
  -f go-deployment/docker-compose.build-ca.yml up -d --build --wait
```

Bundle используется как BuildKit secret при скачивании зависимостей и компиляции и не попадает в образ. Для первичной сборки дополнительного стека укажите оба дополнительных Compose-файла, если требуется CA.

## Схема PostgreSQL и порядок обновления

Для новой базы Docker Compose загружает из образа [актуальную схему](configs/init-db.sql) на пустом томе. Для существующей базы применяйте через `psql` нужные SQL-файлы из [каталога миграций](configs/migrations) по возрастанию номера. Исторический скрипт `control-plane-go/migrations/007_add_is_primary_to_user_organizations.sql` сохранён для справки. Поле `is_primary` на поддерживаемом пути добавляет миграция `009`.

Если база уже поддерживает снимки агента (миграция `012`), следующий блок обновляет граф активов, хранение ключей, отчёты Trivy и начальную учётную запись, затем добавляет в граф локальные интерфейсы, VMware и SNMP. Сделайте [резервную копию](../docs/database/backup-restore.md) и выполните из корня репозитория в Bash.

```bash
(
  set -e
  docker compose --env-file .env -f go-deployment/docker-compose.yml stop control-plane
  for migration in go-deployment/configs/migrations/0{13,14,15,16,17,18,19,20,21,22,23,24,25,26}_*.sql; do
    printf 'Applying %s\n' "$migration"
    docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
      psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - < "$migration"
  done
)
```

Команда рассчитана на стандартное имя базы `aidevops`. Если уже применены миграции из этого диапазона, начните со следующего номера. При ошибке остановка происходит на текущем файле. Каждый файл фиксирует изменения своей транзакцией. После диагностики продолжите с файла, который завершился ошибкой. После успешного применения всех файлов запустите `docker compose --env-file .env -f go-deployment/docker-compose.yml up -d --build --wait control-plane` и проверьте `GET /health` и вход администратора.

Миграция `027` в этот диапазон не входит: она применяется отдельным шагом после `026` — см. [Персистентность аудита](#персистентность-аудита-027).

## Запросы перезапуска служб

Для БД версии 025 примените [миграцию 026](configs/migrations/026_agent_credentials.sql) перед запуском обновлённого Control Plane. При отдельной роли приложения обеспечьте ей SELECT на revoked_agent_keys для триггера регистрации. Проверьте восстановление резервной копии и отсутствие EXECUTE у PUBLIC на retire_agent_key. Не откатывайте список отзыва при возврате версии приложения. [Процедура ротации и замены бессрочных ключей](../docs/engineering-foundation/UO-0257.md)

На существующей БД примените [миграцию 025](configs/migrations/025_service_restart_requests.sql) и [миграцию 029](configs/migrations/029_service_restart_delivery.sql) по порядку, начиная после номера установленной схемы; **`029` — только после `027`**, иначе инвариант порядка нарушится, а SQL это молча разрешит. На свежем томе таблица создаётся автоматически.

Для пилотного комплекта не применяйте `029` вручную: порядок обязателен, и его обеспечивает только `pilot.sh`. Используйте `pilot.sh migrate-026`, затем `pilot.sh migrate-027`, затем `pilot.sh migrate-029` — строго после 027. Каждый шаг проверяет своё предусловие, снимает проверенную резервную копию и отказывается от повторного применения. Номер `028` не используется. Обратной миграции для `029` нет по замыслу: она только добавляет nullable-колонки и частичный индекс, поэтому откат выполняется развёртыванием предыдущей версии приложения, а откат схемы — восстановлением копии, снятой шагом `migrate-029`.

В отдельном тестовом контуре задайте `UNIFIEDOPS_SERVICE_RESTART_REQUESTS=true`. Для доставки также передайте процессу Control Plane `UNIFIEDOPS_SERVICE_RESTART_SIGNING_KEY_FILE` с путём к PEM-файлу Ed25519 PKCS#8 с правами `0600` или `0400`. Для Compose передайте эту переменную и подключите файл только для чтения через локальный override. Control Plane требует mTLS. Публичный ключ настраивается на агенте отдельно. [Контракт REST](../docs/api/control-plane-rest-api.md#запросы-перезапуска-systemd) · [Настройка агента](../docs/agent/configuration.md#перезапуск-служб-systemd)

## Обновление журнала аудита

Для существующей PostgreSQL сделайте резервную копию и остановите Control Plane на время применения миграции. Запустите из корня репозитория.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/010_align_audit_log.sql
```

Миграция поддерживает исходную таблицу `audit_log` из `init-db.sql` и универсальную схему после `008`. При наличии старых таблиц `agent_activity_log` и `activity_log` она переносит записи с исходными UUID и сохраняет сами таблицы под именами с суффиксом `_legacy`. Если старые даты записывались в часовом поясе, отличном от текущего часового пояса сеанса PostgreSQL, задайте исходный часовой пояс сеанса перед запуском. Для новых баз отдельный запуск миграции не требуется. [Скрипт миграции](configs/migrations/010_align_audit_log.sql)

---

## Upgrading agent enrollment

Stop Control Plane and apply migration `011` to an existing database before restarting with the updated binaries. Run from the repository root.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/011_bind_agent_enrollment.sql
```

Fresh databases already contain the new column and index. Existing agent records remain in the database with their approval status and history. After upgrading, provision a distinct client certificate and an organization API key for each agent deployment and approve its new registration. [Agent configuration](../docs/agent/configuration.md#grpc-registration-and-heartbeat)

## Upgrading agent inventory

Apply migration `012` to an existing database before rolling out the updated Control Plane and Agent. Run from the repository root.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/012_agent_inventory.sql
```

Fresh databases already contain the inventory table. [Inventory schema](../docs/database/schema.md#agent_inventory)

## Upgrading the asset graph

Apply migration `013` after `012` before restarting Control Plane with asset graph support. The migration adds the graph tables and reconciles existing snapshots that match each agent's current scope. Run from the repository root.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/013_agent_asset_graph.sql
```

Fresh databases already contain the graph schema. The migration rewrites current inventory rows to build the graph. Use a maintenance window when upgrading a populated inventory. [Schema](../docs/database/schema.md#inventory_assets-и-inventory_relationships)

## Upgrading Docker inventory

Apply migration `014` after `013` before using the Docker collector. The migration extends the existing graph with engine, container and image assets. Run from the repository root.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/014_docker_asset_graph.sql
```

Fresh databases include Docker graph support. Enable collection on a Linux agent by specifying the local Unix socket path. [Agent configuration](../docs/agent/configuration.md#docker-inventory-on-linux)

## Upgrading agent API key storage

Stop Control Plane before applying `015` and restart it with the matching binary. The migration replaces existing plaintext values with SHA-256 digests, preserves existing organization keys, and revokes the old shared bootstrap credential. If the previous database used a custom session time zone for key expiration, use that time zone while applying the migration.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/015_hash_organization_api_keys.sql
```

Fresh databases use hashes from the start. [Agent configuration](../docs/agent/configuration.md#grpc-registration-and-heartbeat)

## Upgrading Trivy image reports

Apply migration `016` after the asset graph migrations to enable image report imports.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/016_trivy_image_scans.sql
```

[Import guide](../docs/security/trivy-image-import.md)

## Creating the first administrator

Start PostgreSQL and Control Plane, then create the first administrator using the installed Control Plane binary. The command accepts a password of 16 to 72 bytes on standard input and records the creation in the audit log. Use a unique username. For a tenant other than the initial one, pass its UUID with `-tenant`.

```bash
read -rs -p 'Administrator password: ' admin_password
printf '\n'
printf '%s\n' "$admin_password" | docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T control-plane \
  ./control-plane bootstrap-admin -username initial-admin -email admin@example.com
unset admin_password
```

For a native installation, set `DATABASE_URL` and pipe the password to `bin/control-plane bootstrap-admin` with the same arguments. Bootstrap stops if the tenant already has an active administrator.

Existing deployments apply migration `017` after `016`. It disables the seeded administrator if its password hash still matches the seed, and ends that account's sessions. If the tenant then has no active administrator, create a new account with a different username.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/017_retire_seed_admin.sql
```

## Добавление локальных интерфейсов в граф

Примените миграцию `018` после `017`. Она строит активы по уже полученным снимкам, которые принадлежат текущим организациям агентов, и сохраняет время исходного наблюдения.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/018_network_interface_assets.sql
```

[Модель активов](../docs/database/schema.md#inventory_assets-и-inventory_relationships)

## Индекс каталога активов

Примените миграцию `019` после `018`, чтобы PostgreSQL могла использовать индекс для просмотра активных активов по времени наблюдения. При большой таблице создавайте индекс в окно обслуживания. Схема новых баз содержит индекс изначально. [Миграция 019](configs/migrations/019_asset_catalog_index.sql)

## Добавление VMware в граф

Примените миграцию `020` после `019` перед подключением VMware-шлюза. Control Plane и агент используют расширенный контракт снимка. Новая база получает схему VMware автоматически. [Миграция 020](configs/migrations/020_vmware_asset_graph.sql) · [Настройка VMware](../docs/agent/configuration.md#vmware-vcenter-inventory)

## Хранение состава Docker-образов

Примените миграцию `021` после `020` перед обновлением Control Plane. Она добавляет таблицу нормализованных SBOM. [Импорт CycloneDX](../docs/security/trivy-image-import.md#состав-образа-в-cyclonedx)

## Добавление SNMPv3 в граф

Примените миграцию `022` после `021` перед подключением SNMPv3-шлюза. В новой базе схема уже содержит типы SNMP-устройств, интерфейсов и связей. [Миграция 022](configs/migrations/022_snmp_asset_graph.sql) · [Настройка SNMPv3](../docs/agent/configuration.md#snmpv3-device-inventory)

## Временные исключения Trivy

Примените миграцию `023` после `022`, чтобы включить историю исключений и их статусы в сводке Trivy. [Руководство](../docs/security/trivy-image-import.md#временные-исключения-для-находок)

## Отчёты Trivy для хостов

Миграция `024` после `023` добавляет хранение отчётов Trivy rootfs для хоста. Примените её перед обновлением Control Plane. [Импорт отчёта хоста](../docs/security/trivy-host-import.md)

## Персистентность аудита (027)

Миграция `027` переводит журнал аудита на исторический снимок и добавляет таблицы `audit_events` и `audit_outbox` с триггером очереди. Она forward-only, требует схему `026`, снимает три внешних ключа у `audit_log` и удаляет функцию `cleanup_old_audit_logs()`. Повторный запуск отклоняется проверкой предусловий: не применяйте файл дважды и не редактируйте его после применения.

Перед переходом сделайте проверенную [резервную копию](../docs/database/backup-restore.md) и остановите Control Plane. На стенде пилота используйте штатную процедуру: она снимает копию, применяет DDL и политику роли приложения одной транзакцией.

```bash
bash go-deployment/ops/pilot.sh migrate-027
```

Для обычного Compose-развёртывания примените файл напрямую.

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops -f - \
  < go-deployment/configs/migrations/027_audit_persistence.sql
```

Колоночные права роли приложения на новые таблицы назначает пилотная процедура [ops/pilot-role.sql](ops/pilot-role.sql); при подключении владельцем схемы дополнительные права не нужны. После применения запустите `docker compose --env-file .env -f go-deployment/docker-compose.yml up -d --build --wait control-plane` и проверьте `GET /health` и вход администратора. Общего мигратора для `027`–`029` пока нет: каждый номер применяется отдельным согласованным шагом. Писателя и API чтения аудита в `027` нет. [Схема аудита](../docs/database/schema.md#audit_events-и-audit_outbox) · [Миграция 027](configs/migrations/027_audit_persistence.sql)

## Резервное копирование и остановка

[Руководство по резервному копированию](../docs/database/backup-restore.md) описывает создание проверенного архива и восстановление в новую БД.

### Отчёт о резервном копировании в Control Plane

Control Plane показывает состояние последней копии, читая квитанцию, которую уже пишет `ops/pilot-backup.sh` после расшифровки архива и его восстановления в одноразовую PostgreSQL. Новых механизмов копирования нет: отчёт только читает файл.

- `UNIFIEDOPS_BACKUP_RECEIPT_FILE` — путь к квитанции `last-backup` (`<epoch> <имя архива>`). Без переменной отчёт показывает «не настроено», а не «всё хорошо».
- `UNIFIEDOPS_BACKUP_ARCHIVE_DIR` — необязательный каталог архивов. Если задан, отчёт проверяет наличие файла и его размер; отсутствие архива помечается как отсутствие данных.

Оба пути задаются только в конфигурации развёртывания и не принимаются из запроса. Для контейнера достаточно смонтировать каталог пилота только для чтения.

**Граница доверия.** Квитанция — обычный текстовый файл без подписи, поэтому каталог `PILOT_DIR` и файл `last-backup` должны принадлежать root и быть недоступны на запись другим пользователям: кто может писать в этот путь, тот может подставить квитанцию на произвольный архив. Монтирование только для чтения защищает Control Plane, но не саму квитанцию; контроль владельца и прав — обязательное условие, а не рекомендация. Тот же принцип уже применяется к ключу копии и каталогу архивов в `ops/pilot-backup.sh`.

Отчёт честно разделяет три разных факта: квитанция подтверждает, что процедура расшифровала архив и восстановила его в одноразовую PostgreSQL **в момент создания**; наличие архива сейчас (`archive_present`) — это только наличие файла и его размер, а не проверка целостности; текущая проверка целостности (`integrity_verified_now`) всегда `false`, потому что Control Plane не хранит ключей и не может перепроверить архив. Полное восстановление в собственную БД восстановления с измеренными RPO/RTO остаётся отдельным этапом приёмки. Путь к квитанции в ответ API не попадает. Доступ к отчёту — только у глобального администратора (глобальная роль `users.role = admin`), администратор организации доступа не получает. Копия защищает всю установку (одна доменная БД для всех организаций), поэтому разреза по организациям нет.

Из корня репозитория:

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml logs --tail 100 control-plane
docker compose --env-file .env -f go-deployment/docker-compose.yml down
```

Команда `down` сохраняет именованные тома. Если подключали мониторинг, передайте тот же дополнительный Compose-файл, с которым запускали стек.
