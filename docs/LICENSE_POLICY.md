# Лицензионная политика и модель поставки

- status: TO-BE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: architecture

Лицензия самого UnifiedOps — **Apache-2.0** — не изменяется без отдельного решения владельца.

## 1. Классы лицензий

| Класс | Значение | Примеры |
|---|---|---|
| **P** | permissive | Apache-2.0, MIT, BSD, MPL-2.0, PostgreSQL License |
| **C** | copyleft (GPL/AGPL) | Zabbix, Wazuh, GLPI, Loki, Grafana, MinIO, PBS |
| **SA** | source-available / fair-code | n8n (Sustainable Use), Dify (modified Apache-2.0) |
| **NC** | не-OSI / запретительные | OpenFrame (Flamingo AI Unified), Tactical RMM, BUSL (Terraform) |

## 2. Модели поставки и обязанности

| Модель | Что делаем | Что обязаны соблюсти |
|---|---|---|
| **Connect** | подключаемся к существующей инсталляции клиента по API | минимум: не модифицируем продукт, не удаляем уведомления, не приписываем себе авторство |
| **Managed Install** | устанавливаем оригинальные пакеты/образы у клиента | + сохранение лицензии и уведомлений, **source offer** (точная версия и ссылка на исходники), отсутствие линковки с нашим кодом, отдельный процесс/контейнер |
| **All-in-One** | поставляем собранный комплект | + все обязанности Managed Install для каждого компонента; запрещены SA/NC-компоненты; copyleft-модификации запрещены |

**Ключевое:** соблюдение GPL/AGPL **не сводится к предупреждению пользователя**. Обязанности: не модифицировать
продукт, не линковать его код с нашим, взаимодействовать по сети/CLI, сохранять уведомления, предоставлять
исходники (или ссылку на точную версию) при распространении бинарников. Нарушение любого пункта — основание
перевести компонент в `REVIEW` или `BLOCK`. Разделение по контейнерам не является юридической гарантией. Взаимодействие out-of-process **не считается
автоматически достаточным** условием совместимости: в каждом случае проверяются точная лицензия, редакция, версия и
способ распространения.

## 3. Матрица по продуктам

| Продукт | Лицензия | Класс | Connect | Managed Install | All-in-One |
|---|---|---|---|---|---|
| MeshCentral | Apache-2.0 | P | ALLOW | ALLOW | ALLOW |
| Trivy, Restic, Kopia, step-ca, Syft, oapi-codegen, MkDocs | Apache/BSD/MIT | P | ALLOW | ALLOW | ALLOW |
| Keycloak, OpenBao, Temporal, LangGraph, Letta, Presidio, LiteLLM | Apache/MIT/MPL | P | ALLOW | ALLOW | ALLOW |
| Zabbix | AGPL-3.0 | C | ALLOW | ALLOW* | REVIEW* |
| Wazuh (core / `src/engine/` v5) | GPLv2 / AGPL-3.0 | C | ALLOW | ALLOW* | REVIEW* |
| GLPI / iTop | GPLv3 / AGPL-3.0 | C | ALLOW | ALLOW* | REVIEW* |
| Grafana, Loki, PBS, NetLock | AGPL-3.0 | C | ALLOW | ALLOW* | REVIEW* |
| **MinIO** | **AGPL-3.0** | C | ALLOW | ALLOW* | REVIEW* |
| Fleet / OneUptime | MIT/Apache + `ee/` | P/SA | ALLOW (core) | ALLOW (core) | BLOCK `ee/` |
| **n8n** | Sustainable Use | SA | REVIEW (внутренние задачи владельца) | **BLOCK** | **BLOCK** |
| **Dify** | modified Apache-2.0 (multi-tenant запрещён) | SA | **BLOCK** | **BLOCK** | **BLOCK** |
| **Open WebUI** | BSD-3 + branding clause | P с условием | REVIEW | REVIEW | REVIEW |
| OpenFrame, Tactical RMM | custom / не-OSI | NC | BLOCK (встраивание) | BLOCK | BLOCK |
| Terraform | BUSL | NC | BLOCK | BLOCK | BLOCK (использовать OpenTofu) |
| River (очередь) | MPL-2.0 | P | ALLOW | ALLOW | ALLOW |
| Caddy, Casbin, CUE, step-ca, oapi-codegen | Apache-2.0 | P | ALLOW | ALLOW | ALLOW |
| Goose, sqlc, Gotenberg, LiteLLM | MIT | P | ALLOW | ALLOW | ALLOW |
| HTMX | 0BSD | P | ALLOW | ALLOW | ALLOW |
| MkDocs, Syft (уточняется по версии) | BSD/Apache | P | ALLOW | ALLOW | ALLOW |
| OpenBao | MPL-2.0 | P | ALLOW | ALLOW | ALLOW (изменения файлов раскрывать) |
| Ansible | GPL-3.0 | C | ALLOW | ALLOW* | REVIEW* (отдельный процесс/CLI, без линковки) |
| **Directus** | **MSCL-1.0-GPL** (source-available, запрет Competing Use) | SA | **BLOCK** | **BLOCK** | **BLOCK** |

`ALLOW*` — с выполнением обязанностей из §2.

Copyleft-компонент не исключается только из-за лицензии: сначала оценивается конкретный способ интеграции и
распространения (Connect / Managed Install / All-in-One) и реальные обязанности. Исключение оформляется отдельным
решением со ссылкой на основание.

## 4. Объектное хранилище (отдельное требование)

- Контракт — **S3 API**; UnifiedOps не зависит от конкретного продукта, смена S3-провайдера не меняет код.
- **MinIO — AGPL-3.0** → `REVIEW`: допустим как отдельный немодифицированный сервис; в All-in-One — только с
  выполнением copyleft-обязанностей.
- **Garage — AGPL-3.0**, не permissive → `REVIEW` с теми же обязанностями, что у MinIO; выигрыша по лицензии нет.
- Другие кандидаты на замену S3-провайдера — **PROPOSED (E0)**: SeaweedFS, Ceph (класс лицензии подтверждается до
  внедрения), а также существующее хранилище клиента (Connect).
- Шифрование бэкапов выполняется до записи в хранилище; ключи хранятся вне объектного хранилища.

## 5. Контроль в CI и при изменениях

1. **При каждом изменении версии зависимости** — повторная проверка лицензии (не только при добавлении).
2. Гейт в CI: SBOM (Syft) + сканирование лицензий (ScanCode/ORT) + наличие `NOTICE`/THIRD-PARTY.
   Офлайн-часть гейта реализована как проверка E0 **B-14** (`scripts/e0/checks/B-14/`): она сверяет `LICENSE`,
   зависимость `go.mod` ↔ `go.sum` ↔ инвентаризацию [`THIRD-PARTY.md`](../THIRD-PARTY.md), теги и digest образов из
   манифестов поставки, и блокирует классы SA/NC. SBOM-скан на релизе эту проверку не заменяет: офлайн-гейт не видит
   состав внутри внешних образов.
3. Автоматическая классификация ALLOW/REVIEW/BLOCK; REVIEW требует решения владельца, BLOCK — запрет сборки.
4. Отслеживание смены лицензий upstream (подписка на релизы, проверка при мажорном обновлении).
5. Для ИИ-моделей — отдельная проверка условий использования весов и коммерческого применения.
6. Прямые Go-импорты GPL/AGPL-кода запрещены; допускается только сетевое/CLI-взаимодействие.
