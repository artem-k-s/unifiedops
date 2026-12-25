# Control Plane REST API

## Базовая информация

**Base URL**: `https://control-plane.example.com:8444/api/v1`

**Authentication**: cookie веб-сессии `session_token`

**Content-Type**: `application/json`

**Versioning**: текущий префикс `/api/v1`

---

## Authentication

Веб-интерфейс создаёт cookie-сессию через `POST /login` с формой `application/x-www-form-urlencoded`. Выход через `POST /logout` завершает сессию и очищает cookie. Запросы изменения от другого origin отклоняются с кодом `403`. При превышении лимита входа ответ `429` содержит `Retry-After`. [Настройки Control Plane](../security/PRODUCTION-SECURITY.md#настройки-control-plane)

### API-ключи организации

Администратор выпускает ключ через `POST /api/v1/api-keys`. Передайте `name`, `organization_id` своего tenant и при необходимости `description` и `expires_at` в RFC 3339. При отсутствии даты или `null` срок составляет 90 дней с момента выпуска. Ответ содержит итоговый `expires_at`. Истечение ключа блокирует также heartbeat и inventory. Значение `key` доступно в ответе создания. `GET /api/v1/api-keys` возвращает метаданные своего tenant, а `DELETE /api/v1/api-keys/:id` отзывает ключ этого tenant.

### POST /api/v1/auth/login

Устаревший JSON-маршрут возвращает `410 Gone`. Вход с веб-сессией использует форму `POST /login` на том же origin.

---

## Agents

### GET /agents

Получить список агентов.

**Query Parameters**:
- `status` (string, optional) - фильтр по статусу: `pending`, `approved`, `rejected`
- `platform` (string, optional) - фильтр по платформе: `linux`, `windows`
- `page` (int, default: 1)
- `per_page` (int, default: 50, max: 100)

**Response** (200 OK):
```json
{
  "data": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "tenant_id": "tenant-uuid",
      "hostname": "web-01.example.com",
      "ip_address": "10.0.1.5",
      "platform": "linux",
      "architecture": "amd64",
      "os_name": "Ubuntu",
      "os_version": "22.04",
      "agent_version": "0.1.0",
      "status": "approved",
      "last_heartbeat": "2026-11-11T10:30:00Z",
      "registered_at": "2026-11-10T08:00:00Z",
      "approved_at": "2026-11-10T09:00:00Z",
      "tags": ["production", "web"],
      "metadata": {
        "datacenter": "dc1",
        "environment": "prod"
      }
    }
  ],
  "pagination": {
    "total": 150,
    "page": 1,
    "per_page": 50,
    "total_pages": 3
  }
}
```

### GET /agents/:id

Получить информацию об агенте.

**Response** (200 OK):
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "tenant_id": "tenant-uuid",
  "hostname": "web-01.example.com",
  "ip_address": "10.0.1.5",
  "platform": "linux",
  "architecture": "amd64",
  "os_name": "Ubuntu",
  "os_version": "22.04",
  "agent_version": "0.1.0",
  "status": "approved",
  "last_heartbeat": "2026-11-11T10:30:00Z",
  "registered_at": "2026-11-10T08:00:00Z",
  "approved_at": "2026-11-10T09:00:00Z",
  "components": {
    "salt_minion": {
      "status": "running",
      "version": "3006.0"
    },
    "otel_collector": {
      "status": "running",
      "version": "0.90.0"
    },
    "glpi_agent": {
      "status": "running",
      "version": "1.5"
    }
  },
  "tags": ["production", "web"],
  "metadata": {}
}
```

### GET /agents/:id/activity

Возвращает события агента от новых к старым. Для запроса нужна веб-сессия Control Plane с cookie `session_token`. Администратор читает журнал агентов своего tenant. Оператор и наблюдатель читают журналы агентов организаций, в которых у них есть активное членство.

`limit` принимает целое число от 1 до 500. Без корректного значения сервер возвращает до 100 событий. Успешный ответ содержит JSON-массив событий с полями `id`, `event_type`, `timestamp`, `actor`, `action` и `status`. Для агента без событий ответ содержит `null`.

Для недоступного или неизвестного агента сервер возвращает `404`. Без веб-сессии сервер направляет на страницу входа с кодом `303`. [Поля и хранение журнала](../database/schema.md#audit_log)

### GET /agents/:id/inventory

В карточке агента кнопка **View Inventory** открывает страницу последнего снимка с временем сбора и получения, сведениями об оборудовании и ОС, числом служб, пакетов и объектов Docker, а также таблицей локальных интерфейсов. Кнопка **View JSON** открывает полный отчёт. Страница применяет те же ограничения tenant и организации, что и REST.

Возвращает последний снимок в полях `collected_at`, `received_at` и `report`. В `report` находятся `agent_id`, время сбора, данные ОС и оборудования. Поля Protocol Buffers типа `int64`, например `memory_total`, представлены строками.

При успешном сборе служб снимок содержит `report.service_inventory`. Элементы `services` передают имя, отображаемое имя, состояние, тип и признак автозапуска. Если поле `enabled` отсутствует в элементе, его значение равно `false`. Пустой объект `service_inventory` означает, что сбор завершился успешно и служб в снимке нет. Отсутствие объекта означает, что данные о службах не получены. [Контракт отчёта](../../control-plane-go/api/proto/agent.proto)

При успешном сборе пакетов снимок содержит `report.package_inventory`. Элемент `packages` включает `name`, `source` и доступные `version` и `architecture`. Источники имеют значения `dpkg`, `rpm`, `apk` или `windows-uninstall`. Пустой объект означает успешный сбор без записей. При недоступном источнике поле отсутствует, а остальные части снимка сохраняются.

При успешном сборе локальных интерфейсов `report.network_inventory.interfaces` содержит имя, MTU, состояние, доступный аппаратный адрес и адреса с префиксами. Loopback-интерфейсы исключены. Пустой `network_inventory` означает успешный сбор без интерфейсов, отсутствие поля означает недоступные данные.

Если настроен сбор Docker, `report.docker_inventory` содержит сведения о движке, контейнерах и образах. `image_id` у контейнера соответствует ID конфигурации образа. Доступные digest репозиториев приходят отдельно в `repo_digests`. [Настройка агента](../agent/configuration.md#docker-inventory-on-linux)

Если для агента настроен vCenter, `report.vmware_inventory` содержит UUID экземпляра vCenter, название, версию, сборку, список хостов ESXi и виртуальных машин. Хосты содержат состояние подключения, число CPU-потоков и объём памяти. Для ВМ доступны состояние питания, число vCPU, объём памяти в MiB и исходный ID хоста, если vCenter открыл его учётной записи. [Настройка VMware](../agent/configuration.md#vmware-vcenter-inventory)

Агент с источником SNMPv3 передаёт `report.snmp_inventory` с идентификатором SNMP engine, именем, описанием и системным OID устройства. `interfaces` содержит `ifIndex`, имя, тип, MTU, доступный аппаратный адрес и состояния порта. При недоступном или неполном сборе раздел отсутствует. [Настройка SNMPv3](../agent/configuration.md#snmpv3-device-inventory)

Запрос использует cookie веб-сессии и те же ограничения tenant и организации, что и карточка агента. Сервер возвращает `404` для недоступного агента или при отсутствии снимка для его текущей организации. Без сессии запрос перенаправляется на страницу входа с кодом `303`.

Агент отправляет снимок через gRPC `ReportInventory`. Control Plane проверяет API-ключ организации и привязку mTLS-сертификата. Повторный отчёт с тем же временем сбора или более старый отчёт в той же организации оставляет текущий снимок без изменений. После перевода агента в другую организацию снимок прежней организации скрыт до получения нового.

### GET /agents/:id/services

Карточка агента получает массив служб из раздела `service_inventory` актуального снимка. Успешный пустой сбор возвращает `[]`. Если раздел отсутствует, для совместимости выдаются доступные записи прежнего механизма сбора. Имена и подписи возвращаются в UTF-8. Действуют те же ограничения tenant и организации, что и для карточки агента.

### Запросы перезапуска systemd

При `UNIFIEDOPS_SERVICE_RESTART_REQUESTS=true` администратор tenant может создать запрос через `POST /agents/:id/service-restart-requests` с JSON `{"unit":"example.service"}`. Нужны активный Linux-агент с привязанным сертификатом и наблюдение этой systemd-службы за последние 15 минут. Ответ `201` содержит UUID запроса и срок, до которого его можно подтвердить.

Второй администратор того же tenant подтверждает его через `POST /service-restart-requests/:requestId/approve`. Ответ `200` содержит идентификатор подтвердившего и пятиминутный срок утверждённого запроса. Для недоступного или непригодного запроса возвращается `404`. Успешные переходы и записи аудита сохраняются вместе. При включённой доставке агент получает подписанное задание через gRPC по mTLS. Выдача и результат записываются в журнал аудита.

### GET /agents/:id/assets

Возвращает граф активов текущей организации агента. Ответ содержит `agent_id`, список `assets` и список `relationships`. В активе есть стабильный UUID, тип, источник, исходная идентичность, имя, атрибуты и время наблюдения и приёма. Связи содержат `source_id`, `target_id` и тип связи. Хост связан со службами через `hosts_service` и с установленными пакетами через `has_installed_package`.

Docker добавляет активы `docker_engine`, `docker_container` и `docker_image`. Связи `has_docker_engine`, `hosts_docker_container` и `has_docker_image` показывают принадлежность хосту и движку. Связь `uses_docker_image` соединяет контейнер с образом с совпадающим ID конфигурации.

Локальные адаптеры представлены активами `network_interface` с источником `agent` и связью `has_network_interface` с хостом. В `external_id` хранится имя интерфейса. MTU, аппаратный и IP-адреса обновляются внутри того же актива. Если раздел `network_inventory` пропущен, граф удерживает интерфейсы с прежним временем наблюдения. При успешном пустом сборе они исчезают из выдачи.

Источник `vmware` добавляет активы `vmware_vcenter`, `vmware_host` и `vmware_vm`. Внешняя идентичность хоста и ВМ содержит UUID vCenter и Managed Object ID. Связь `observes_vcenter` соединяет агент-шлюз с vCenter, а `manages_vmware_host` и `manages_vmware_vm` связывают vCenter с управляемыми объектами. Связь `hosts_vmware_vm` указывает на текущий видимый хост. Перемещение ВМ обновляет связь и сохраняет UUID ВМ, если Managed Object ID остался прежним.

Источник `snmp` добавляет активы `snmp_device` и `snmp_interface`. Устройство идентифицируется по SNMP engine ID, интерфейс — по паре engine ID и `ifIndex`. Связь `observes_snmp_device` указывает от агента-шлюза к устройству, `has_snmp_interface` — от устройства к интерфейсу. Изменение имени порта сохраняет UUID при прежнем `ifIndex`.

Старый снимок из прежней организации и выбывшие активы в графе не видны. Если агент прислал снимок без раздела служб или пакетов, прежние активы этого раздела сохраняют своё время наблюдения. При успешном пустом сборе они исчезают из выдачи. Граф доступен по веб-сессии с теми же ограничениями tenant и организации, что и инвентарь. Ответ `404` означает, что граф отсутствует или недоступен. [Модель активов](../../memory-bank/decisions/ADR-0004-agent-asset-graph.md)

### GET /assets

Возвращает каталог активных активов, доступных веб-сессии. Администратор видит текущие активы своего tenant. Операторы и наблюдатели видят активы организаций, в которых у них есть активное членство. Данные прежней организации агента и выбывшие активы исключаются.

| Параметр | Действие |
| --- | --- |
| `organization_id` | Ограничивает выборку доступной организацией. |
| `agent_id` | Ограничивает выборку доступным агентом. |
| `kind` | Ограничивает выборку типом `host`, `network_interface`, `service`, `installed_package`, `docker_engine`, `docker_container`, `docker_image`, `vmware_vcenter`, `vmware_host`, `vmware_vm`, `snmp_device` или `snmp_interface`. |
| `q` | Ищет подстроку в имени актива или хоста без учёта регистра. Поддерживает до 200 символов. |
| `observation` | `latest` выбирает активы из последнего снимка агента. `earlier` выбирает прежние наблюдения, сохранённые после частичного снимка. |
| `limit` | Размер страницы от 1 до 100. По умолчанию 50. |
| `cursor` | Продолжение выдачи из поля `next_cursor`. Передавайте с теми же фильтрами. |

Ответ содержит массив `assets`. Для каждого актива выдаются UUID, тип, источник, имя, агент, организация, времена наблюдения и приёма и флаг `observed_in_latest_snapshot`. Этот флаг относится к составу снимка. Время наблюдения показывает его возраст. Порядок задаётся временем наблюдения от новых к старым и UUID при совпадении времени. На последней странице поля `next_cursor` нет. Активы, обновившиеся при пролистывании, могут перейти на предыдущую страницу. Неправильный фильтр возвращает `400`. Явный запрос недоступного агента или организации возвращает `404`.

В веб-интерфейсе каталог доступен в разделе **Assets** и по кнопке **View Assets** в карточке снимка агента. Имя актива открывает карточку с атрибутами и связанными активами.

### GET /assets/:assetId

Карточка актива доступна в веб-интерфейсе по `/assets/:assetId`. REST возвращает метаданные каталога, `external_id`, `attributes`, время последнего снимка агента и флаг `observed_in_latest_snapshot`. При частичном снимке карточка показывает время прежнего наблюдения актива.

В `relationships` входят связи с активными соседями из того же графа. Поле `direction` имеет значение `outgoing`, если связь начинается в выбранном активе, или `incoming`, если заканчивается в нём. Каждая запись содержит тип связи, UUID, имя и тип соседа. Используйте `related_page`, начиная с 1. Ответ включает `relationship_total`, номер страницы и размер страницы 50. Для неизвестного, выбывшего или недоступного актива API возвращает `404`. Docker-образ с отчётом Trivy содержит флаг `has_trivy_report`; карточка даёт ссылку на отчёт. Поле `has_trivy_sbom` показывает наличие импортированного состава образа.

### GET /assets/:assetId/software

Показывает состав активного Docker-образа с импортированным SBOM. `q` ищет до 200 символов в имени компонента, версии или PURL без учёта регистра. `page` задаёт номер страницы от 1, размер страницы — 25. В ответе доступны число всех компонентов, число совпавших с фильтром и страница нормализованных компонентов. Для неизвестного, выбывшего, недоступного образа или образа без SBOM API возвращает `404`.

Поле `matching_findings` считает уникальные идентификаторы из последнего отчёта Trivy при точном совпадении имени пакета, установленной версии и экосистемы. Источник можно проверить по `scan_imported_at`. Карточка состава в интерфейсе доступна по `/assets/:assetId/software`.

### Отчёты Trivy

`PUT /api/v1/agents/:id/assets/:assetId/scans/trivy` импортирует отчёт для известного Docker-образа. Для записи нужна веб-сессия администратора или оператора с доступом к агенту. Несовпадающий digest возвращает `422`, недоступный актив — `404`. `GET` по тому же маршруту возвращает последний импорт и список нормализованных находок в пределах текущей области доступа. [Импорт отчёта](../security/trivy-image-import.md)

`GET /api/v1/security/trivy/summary` возвращает `image_assets`, `scanned_images`, `severity_counts` и до 50 `priority_findings` по всем доступным образам. Дополнительный параметр `organization_id` ограничивает сводку выбранной организацией. [Сортировка и покрытие](../security/trivy-image-import.md#сводка-и-приоритеты)

`PUT /api/v1/agents/{agentId}/assets/{assetId}/sbom/trivy` импортирует CycloneDX JSON для того же типа активного Docker-образа. Чтение последнего состава использует `GET` по тому же маршруту. Ответ содержит `image_digest`, `spec_version`, времена генерации и импорта, `component_count` и массив нормализованных `components`. Пустой SBOM может содержать состав из нуля компонентов.

Запись отчётов и SBOM доступна администратору tenant и оператору с активной ролью `org_admin` или `org_user` в организации агента. Несовпадение digest возвращает `422`, тело более 8 МиБ возвращает `413`. [Руководство Trivy](../security/trivy-image-import.md)

`GET /api/v1/assets/{assetId}/findings` возвращает до 25 находок на страницу для активного образа. Параметры `q` и `state` фильтруют по уязвимости или пакету и состоянию `open` или `excepted`. Используйте `page`, начиная с 1. Поля `finding_id`, `exception_id` и `exception_expires_at` связывают находку с временным исключением.

`GET /api/v1/assets/{assetId}/finding-exceptions` возвращает историю решений в пределах доступа к образу. `matches_latest_report` показывает наличие той же находки в текущем отчёте. `POST` по этому адресу принимает `finding_id`, `reason` и будущую дату `expires_at` в RFC 3339. Активное решение для этой находки возвращает `409`. Администратор tenant может отозвать решение через `DELETE /api/v1/assets/{assetId}/finding-exceptions/{exceptionId}`. Успешный отзыв возвращает `204`.

`PUT /api/v1/agents/{agentId}/assets/{assetId}/scans/trivy/rootfs` импортирует находки OS-пакетов из отчёта Trivy v2 для хоста. Требуется полный список пакетов (`--list-all-pkgs`) и совпадение имени, версии и архитектуры каждого пакета с текущим снимком выбранного менеджера пакетов. Поддерживаются `apk`, `dpkg` и `rpm`. Для RPM принимаются отчёты семейств AlmaLinux, Amazon Linux, CentOS, Fedora, Oracle Linux, Red Hat, Rocky Linux, SLES и openSUSE. При несовпадении ответ `422`, при превышении 16 МиБ — `413`.

`GET` по этому же маршруту возвращает до 25 находок на страницу. `q` ищет по имени пакета и идентификатору уязвимости, `page` задаёт номер страницы от 1. Поле `matches_current_inventory` показывает, совпадает ли состав пакетов с текущим снимком. В карточке хоста есть ссылка **View Host Findings**. [Импорт отчёта хоста](../security/trivy-host-import.md)

`GET /api/v1/security/trivy/fixes` возвращает до 25 групп исправлений Trivy на страницу. Фильтры `organization_id`, `kind` (`host` или `docker_image`), `q` по пакету или имени актива и `page` сужают выдачу. Группа включает один актив, пакет, установленную версию, экосистему и указанную Trivy исправленную версию. В ответ входят `highest_severity` и число уникальных открытых находок. Отчёт хоста участвует при совпадении с текущим набором пакетов. В веб-интерфейсе список доступен по `/security/fixes`.

### История команд и устаревшие операции

`GET /commands/:id` читает историческую запись в пределах tenant и организации агента. Устаревшие маршруты запуска произвольных команд, управления службами, опроса очереди, приёма результатов и синхронизации служб возвращают `410 Gone`. Текущая инвентаризация служб использует gRPC `ReportInventory`.

### POST /agents/:id/approve

Утвердить агента.

**Request**:
```json
{
  "notes": "Approved by John Doe"
}
```

**Response** (200 OK):
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "approved",
  "certificate": "-----BEGIN CERTIFICATE-----\n...",
  "approved_at": "2026-11-11T10:30:00Z"
}
```

### POST /agents/:id/reject

Отклонить агента.

**Request**:
```json
{
  "reason": "Unauthorized agent"
}
```

**Response** (200 OK):
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "rejected",
  "rejected_at": "2026-11-11T10:30:00Z"
}
```

### DELETE /agents/:id

Удалить агента.

**Response** (204 No Content)

### PUT /agents/:id/tags

Обновить теги агента.

**Request**:
```json
{
  "tags": ["production", "web", "nginx"]
}
```

**Response** (200 OK):
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "tags": ["production", "web", "nginx"]
}
```

---

## Inventory

### GET /inventory

Получить агрегированные данные инвентаризации.

**Query Parameters**:
- `agent_id` (uuid, optional)
- `type` (string, optional): `hardware`, `software`, `network`

**Response** (200 OK):


---

## Jobs

### POST /jobs

Создать задание.

**Request**:
```json
{
  "job_type": "salt.cmd.run",
  "target_type": "agent_ids",
  "target_ids": ["agent-uuid-1", "agent-uuid-2"],
  "payload": {
    "command": "systemctl restart nginx",
    "timeout": 30
  },
  "approval_required": false,
  "scheduled_at": null
}
```

**Job Types**:
- `salt.cmd.run` - выполнить команду
- `salt.service.restart` - перезапустить сервис
- `salt.pkg.install` - установить пакет
- `salt.state.apply` - применить Salt state
- `inventory.refresh` - обновить инвентаризацию

**Target Types**:
- `agent_ids` - конкретные агенты по ID
- `tags` - агенты с определенными тегами
- `all` - все агенты

**Response** (201 Created):
```json
{
  "id": "job-uuid",
  "job_type": "salt.cmd.run",
  "status": "pending",
  "target_count": 2,
  "created_at": "2026-11-11T10:30:00Z",
  "created_by": "user-uuid"
}
```

### GET /jobs

Получить список заданий.

**Query Parameters**:
- `status` (string, optional): `pending`, `running`, `completed`, `failed`
- `job_type` (string, optional)
- `page` (int, default: 1)
- `per_page` (int, default: 50)

**Response** (200 OK):
```json
{
  "data": [
    {
      "id": "job-uuid",
      "job_type": "salt.cmd.run",
      "status": "completed",
      "target_count": 2,
      "success_count": 2,
      "failed_count": 0,
      "created_at": "2026-11-11T10:30:00Z",
      "completed_at": "2026-11-11T10:30:15Z"
    }
  ],
  "pagination": {
    "total": 100,
    "page": 1,
    "per_page": 50
  }
}
```

### GET /jobs/:id

Получить детали задания.

**Response** (200 OK):
```json
{
  "id": "job-uuid",
  "job_type": "salt.cmd.run",
  "status": "completed",
  "executions": [
    {
      "id": "exec-uuid-1",
      "agent_id": "agent-uuid-1",
      "hostname": "web-01.example.com",
      "status": "completed",
      "output": {
        "stdout": "Job for nginx.service finished successfully.",
        "exit_code": 0
      }
    }
  ]
}
```

### POST /jobs/:id/cancel

Отменить задание.

**Response** (200 OK):
```json
{
  "id": "job-uuid",
  "status": "cancelled",
  "cancelled_at": "2026-11-11T10:35:00Z"
}
```

---

## Policies

### GET /policies

Получить список политик.

**Response** (200 OK):
```json
{
  "data": [
    {
      "id": "policy-uuid",
      "name": "Production Changes Approval",
      "policy_type": "approval",
      "enabled": true,
      "rules": {
        "conditions": [
          {
            "field": "agent.tags",
            "operator": "contains",
            "value": "production"
          }
        ]
      }
    }
  ]
}
```

### POST /policies

Создать политику.

**Response** (201 Created)

---

## Error Responses

Все ошибки возвращаются в едином формате:

```json
{
  "error": {
    "code": "RESOURCE_NOT_FOUND",
    "message": "Agent not found",
    "details": {
      "agent_id": "550e8400-e29b-41d4-a716-446655440000"
    }
  }
}
```

**HTTP Status Codes**:
- `400 Bad Request` - невалидные данные
- `401 Unauthorized` - не аутентифицирован
- `403 Forbidden` - недостаточно прав
- `404 Not Found` - ресурс не найден
- `409 Conflict` - конфликт
- `422 Unprocessable Entity` - валидация не прошла
- `429 Too Many Requests` - rate limit exceeded
- `500 Internal Server Error` - внутренняя ошибка

```json
{
  "data": [
    {
      "id": "inv-uuid",
      "agent_id": "agent-uuid",
      "hostname": "web-01.example.com",
      "inventory_type": "full",
      "hardware": {
        "manufacturer": "Dell",
        "model": "PowerEdge R640",
        "serial_number": "SN12345",
        "cpu_count": 16,
        "cpu_model": "Intel Xeon Gold 6130",
        "memory_total": 68719476736
      },
      "os": {
        "name": "Ubuntu",
        "version": "22.04",
        "kernel": "5.15.0-84-generic"
      },
      "collected_at": "2026-11-11T10:00:00Z"
    }
  ]
}
```

### POST /inventory/:agent_id/refresh

Запросить обновление инвентаризации.

**Response** (202 Accepted):
```json
{
  "message": "Inventory refresh scheduled",
  "job_id": "job-uuid"
}
```
