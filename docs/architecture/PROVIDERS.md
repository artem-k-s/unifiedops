# Провайдеры, функциональные контракты и заменяемость

- status: TO-BE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: architecture

## 1. Принцип

Любая функциональная область покрывается **провайдером** — сторонним продуктом, который сохраняет собственную
архитектуру, хранилище, агентов и жизненный цикл. UnifiedOps предоставляет минимальный функциональный контракт,
конкретные адаптеры и декларацию возможностей (capabilities).

Порядок приоритета: готовый продукт → его официальный API/SDK → готовый коннектор → сгенерированный клиент →
готовый фреймворк → минимальный собственный адаптер → собственная реализация (только как исключение).

## 2. Минимальные контракты по областям

| Область | Контракт (методы) | Основной провайдер | Альтернативы |
|---|---|---|---|
| Remote Access / RMM | `ListDevices`, `OpenSession`, `RunTypedCommand`, `InstallPackage` | MeshCentral | RustDesk, Guacamole (только LAN) |
| Monitoring | `ListProblems`, `GetHostState`, `ListMaintenance`, `CreateMaintenance` | Zabbix | VictoriaMetrics/Prometheus, Checkmk, Netdata |
| Service Desk / CMDB | `CreateTicket`, `UpdateTicket`, `LinkObject`, `ListTickets` | GLPI | iTop, Zammad |
| Security / SIEM | `ListAlerts`, `GetAgentStatus`, `AckAlert` | Wazuh | — (профиль Security) |
| Vulnerability Management | `StartScan`, `GetFindings`, `GetScanStatus` | Trivy | Grype, Greenbone |
| Automation | `RunJobTemplate`, `GetJobStatus`, `CancelJob` | Ansible + AWX/Semaphore | SaltStack, Rundeck |
| Backup | `ListJobs`, `GetLastResult`, `VerifyRestore` | Restic | Kopia, PBS |
| Identity | `Authenticate`, `SyncGroups`, `ListUsers` | Keycloak (OIDC) | внешний OIDC, Authentik, AD-мост |
| Inventory | `CollectFacts`, `GetInstalledSoftware`, `Query` | osquery/Fleet | GLPI Agent, Zabbix facts |
| Telemetry | `QueryRange`, `QueryInstant` | VictoriaMetrics | Prometheus |
| Virtualization | `ListVMs`, `GetHosts`, `PowerAction` | Proxmox | vCenter, Incus/LXD |
| Network | `ListDevices`, `GetInterfaces` | SNMPv3 | NetBox, LibreNMS |
| Provisioning | `Plan`, `Apply` (только с approval) | OpenTofu | cloud-init |

Контракт описывает **потребность UnifiedOps**, а не полный API продукта. Возможности сверх контракта доступны
через deep-link в оригинальный интерфейс.

### 2.1 Единственный владелец домена данных

Один функциональный домен имеет одного рекомендованного владельца, второй продукт того же класса допускается только
для проверки заменяемости (drill) или по требованию клиента:

| Домен | Владелец | Второй продукт |
|---|---|---|
| Service Desk и ITAM | **GLPI** | iTop или Zammad — только drill/по требованию |
| Сеть, IPAM, DCIM | **NetBox** (read-only через официальный `go-netbox`) | SNMP-опрос через Zabbix |
| RMM, терминал, рабочий стол | **MeshCentral** | — |
| Мониторинг | **Zabbix** (допустима VictoriaMetrics) | — |
| События безопасности | **Wazuh** | — |
| Уязвимости и SBOM | **Trivy** | — |
| Бэкапы | Restic / Kopia / PBS | — |

Две конкурирующие модели владения одними данными не создаются. UnifiedOps владеет каноническими идентификаторами,
связями и политиками, а не копией прикладных данных продукта.

## 3. Модель данных

```
provider_instance(id, company_id, domain, product, endpoint, secret_ref, version, caps, health, managed_by)
provider_ref(id, internal_object_id, provider_instance_id, object_type, external_id,
             confidence, first_seen, last_seen, status)
provider_route(company_id, domain, capability, provider_instance_id, priority, scope_selector)
```

- **Внутренние идентификаторы первичны.** Ни один внешний ID не используется как первичный ключ доменной модели.
- `provider_ref` хранит связь с внешним объектом; при замене провайдера старые ссылки сохраняются для отката.
- `provider_route` позволяет несколько провайдеров одной области и маршрутизацию по scope (компания, теги, критичность).

## 4. Capabilities

Каждый провайдер объявляет поддерживаемые возможности: `problems.read`, `maintenance.write`, `ticket.create`,
`session.desktop`, `command.typed`, `scan.start`, `backup.verify`, `vm.power` и т.п., а также лимиты
(страница, таймаут, параллелизм).

- UI/API показывают только поддержанное; неподдержанное возвращает `409 capability_not_supported` с подсказкой,
  какой провайдер в области умеет.
- Возможности снимаются **capability probe** при подключении и периодически.
- Различия продуктов не «сглаживаются» искусственно.

## 5. Замена провайдера и смена экземпляра — разные проверки

| Проверка | Что делается | Критерий |
|---|---|---|
| **Замена провайдера** | второй **другой** продукт (например GLPI → Zammad или iTop) | контрактные тесты на обоих; переключение `provider_route` без кода; откат |
| **Смена экземпляра** | второй экземпляр того же продукта (второй GLPI, второй Zabbix) | отсутствие дублей активов; маршрутизация по scope; аудит переключения |

Порядок замены: добавить `provider_instance` → реконсиляция по natural key → переключить маршрут → параллельная
работа (старый — только чтение) → подтверждение → вывод старого.

## 6. Контрактные тесты и совместимость

- Один параметризованный набор тестов на контракт; адаптер обязан его пройти.
- Тесты выполняются против **закреплённой версии** продукта (контейнер), в CI.
- При смене версии провайдера — отдельный PR: probe + контрактные тесты + проверка лицензии.
- Поддерживается одна мажорная версия каждого продукта за раз; матрица — в `docs/COMPATIBILITY_MATRIX.md`.

## 7. Что не делается

- Не создаётся универсальная платформа плагинов, динамическая загрузка адаптеров, DSL на каждый продукт.
- Не вводится общий «Provider SDK» заранее; общие абстракции выделяются после третьего однотипного адаптера.
- Не используется количество адаптеров как единственный критерий ввода workflow-движка; критерий — потребность в
  durable-исполнении, ветвлениях, повторах и восстановлении после сбоя (см. `docs/ROADMAP.md`).
