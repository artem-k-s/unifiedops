# План тестирования UnifiedOps

UnifiedOps состоит из Go Control Plane с REST, gRPC и серверными HTML-шаблонами, отдельного Go Agent и PostgreSQL. Браузерный интерфейс загружает Alpine.js и Bootstrap. JavaScript используется для внешних HTTP-проверок и сценария Playwright в Edge.

## Что проверяем

| Область | Проверки и ожидаемый результат | Состояние |
| --- | --- | --- |
| HTTP и HTML | `GET /health` возвращает `200` и JSON со статусом `healthy`. `GET /login` возвращает `200` и форму входа. | JS smoke |
| Доступ гостя | `GET /` и `GET /api/v1/agents` возвращают `303` с `Location: /login`. Пустой `POST /login` возвращает `303` с `Location: /login?error=missing_credentials` и без новой сессии. | JS smoke |
| Вход и выход | Вход с тестовой учётной записью выдаёт cookie `HttpOnly`. После выхода прежняя cookie теряет доступ к защищённой странице. Неверный пароль возвращает ошибку без новой сессии. | JS integration |
| Права и изоляция | `admin` видит списки своего tenant. `operator` и `viewer` видят списки своих организаций. Детали организации своего tenant разрешены `admin` и закрыты для остальных ролей. | JS integration и Go |
| Чтение по идентификатору | Свои ресурсы доступны в рамках tenant или организации. Для недоступных агентов, пользователей и организаций проверяется `404`. Счётчики агентов используют область видимости текущей сессии. | JS integration |
| Журнал агента | События сохраняются в общей схеме и выдаются с ограничением по количеству. Событие чужого tenant исключается из выдачи. Для агента другой организации или tenant возвращается `404`. | Go integration |
| Интерфейс агентов | Вход администратора, фильтр организации на Dashboard, выход и повторное открытие защищённого URL. | Playwright в Edge |
| Agent, gRPC и mTLS | Конфигурация TLS, вызов gRPC с доверенным сертификатом, отказ при отсутствии сертификата или чужом CA, блокировка произвольных команд. | Go |
| Регистрация и heartbeat | Вызовы по mTLS с ключом организации, повторная регистрация, отказ для чужого tenant, организации или сертификата и для отозванного ключа. | Go integration |
| Инвентаризация агента | Сохранение по gRPC, чтение через HTTP, обработка запоздавших отчётов и защита данных при смене организации. | Go integration |
| Инвентарь служб | Службы проходят через mTLS и REST. Проверяются непустой снимок, успешный пустой сбор и отсутствие данных о службах. | Go integration |
| Инвентарь пакетов | Разбор dpkg/RPM, сохранение имени, версии, архитектуры и источника, различие между пустым результатом и отсутствием данных. | Go unit и integration |
| Граф активов | Хост, типизированные связи, стабильность UUID, сохранение времени наблюдения при частичном отчёте, выбытие и изоляция при смене организации. | Go integration |
| Docker-инвентарь | GET по локальному сокету, хост, контейнер, образ, digest и связи. Проверяется сохранение последнего наблюдения и выбытие после пустого сбора. | Go unit и integration |

Для авторизованного сценария отправляйте поля `username` и `password` как форму на `POST /login` и используйте выданную сервером cookie-сессию. JSON-маршрут `POST /api/v1/auth/login` пока возвращает заглушку, поэтому полноценный вход проверяется через веб-форму. [Роутер](../../control-plane-go/internal/api/rest/rest.go) · [Обработчик веб-входа](../../control-plane-go/internal/api/rest/handlers_web.go) · [Middleware сессии](../../control-plane-go/internal/auth/middleware.go)

`/health` проверяет доступность HTTP-сервера. Для проверки доступа к БД используйте сценарий с запросом данных. Получение HTML в Node.js проверяет рендеринг шаблона на сервере. Работу Alpine.js, DOM и навигации проверяйте в браузере.

## Как написать новый тест

1. Сформулируйте наблюдаемое поведение и выберите ближайший к нему уровень. Для HTTP используйте `tests/js/`, для логики Control Plane и Agent добавляйте Go-тест рядом с соответствующим пакетом. Изменения ролей и видимости данных проверяйте через запрос к серверу.
2. Назовите тест по действию и ожидаемому результату. Для HTTP-проверок используйте суффикс `.test.mjs`, `node:test` и `node:assert/strict`. [Пример в репозитории](../../tests/js/smoke/control-plane.test.mjs)
3. Подготовьте данные теста, выполните действие, проверьте результат. Для HTTP фиксируйте статус, ключевые поля и заголовки. При проверке `303` передайте `redirect: 'manual'`, чтобы получить ответ перенаправления. Задайте тайм-аут запроса через `AbortSignal.timeout`.
4. Для авторизованных тестов создавайте отдельную сессию на роль и используйте уникальные синтетические данные. Убирайте созданные записи после теста или запускайте его на одноразовой БД. В выводе оставляйте статусы, идентификаторы сценариев и безопасные диагностические данные. Храните тестовые пароли и токены в окружении.
5. Для Playwright используйте локаторы по роли и доступному имени и ожидайте наблюдаемое состояние через `expect`. Создавайте отдельный контекст браузера на пользователя. Первый сценарий для автоматизации — вход, открытие списка агентов и выход. [Документация Playwright о написании тестов](https://playwright.dev/docs/writing-tests)
6. Запустите целевой тест, затем затронутый набор. В отчёте к изменению укажите команду, результат, пропуски и требования к окружению. [Запуск в Windows 11](TESTING_WINDOWS_JS.md)

## Go-тесты при изменениях сервера или агента

Выполняйте команды из корня репозитория. Быстрый прогон Control Plane с `-short` пропускает сценарии с БД и RBAC. При обычном запуске Go-тесты с PostgreSQL используют явно заданный `TEST_DATABASE_URL`.

```powershell
Push-Location .\infra-agent-go
go test -count=1 -short ./...
Pop-Location

Push-Location .\control-plane-go
go test -count=1 ./internal/tlsconfig
Pop-Location
```

Для `internal/tlsconfig` нужны файлы в `control-plane-go/testdata/certs`. В чистом клоне из корня в Git Bash с OpenSSL создайте каталоги и запустите генерацию. [Инструкция тестовых сертификатов](../../control-plane-go/testdata/README.md)

```bash
cd control-plane-go/testdata
bash generate-test-certs.sh
```

### Полный Go-прогон с PostgreSQL

Помощники Go-тестов очищают таблицы целиком. Используйте одноразовую БД `unifiedops_js`. Выполните команды после остановки тестового Control Plane и до остановки PostgreSQL. `-p 1` запускает пакеты последовательно. [Локальный стенд](TESTING_WINDOWS_JS.md#локальный-стенд-с-чистой-postgresql) · [Помощники Go-тестов БД](../../control-plane-go/internal/database/test_helpers.go)

```powershell
if ($env:DATABASE_URL -notmatch '@127\.0\.0\.1:15434/unifiedops_js(\?|$)') {
    throw 'DATABASE_URL должен указывать на одноразовую БД unifiedops_js.'
}
$env:TEST_DATABASE_URL = $env:DATABASE_URL
Push-Location .\control-plane-go
go test -count=1 -p 1 ./...
Pop-Location
Remove-Item Env:TEST_DATABASE_URL
```

Новые контейнеры получают колонки RBAC из `init-db.sql`. Если локальная тестовая БД уже была инициализирована старой схемой, примените миграцию `009` к этой БД. Она добавляет отсутствующие колонки и индексы с сохранением существующих записей. Назначение организации остаётся пустым у агентов, которые ранее её не имели. [Начальная схема](../../go-deployment/configs/init-db.sql) · [Миграция 009](../../go-deployment/configs/migrations/009_align_rbac_schema.sql)

Для уже запущенного тестового сервиса `postgres-test` из Compose выполните из корня репозитория следующую команду.

```powershell
Get-Content -Raw -LiteralPath 'go-deployment/configs/migrations/009_align_rbac_schema.sql' |
    docker compose -f go-deployment/docker-compose.yml exec -T postgres-test psql -X -v ON_ERROR_STOP=1 -U aidevops -d aidevops_test -f -
```

### Проверки mTLS

Транспортные mTLS-тесты проверяют gRPC-вызов `Register` без PostgreSQL. Причина отказа для отсутствующего или недоверенного сертификата проверяется на стороне TLS-сервера. Тесты регистрации, heartbeat и инвентаризации используют отдельный экземпляр gRPC-сервера и PostgreSQL. [Набор mTLS](../../control-plane-go/tests/integration/tls_mtls_test.go) · [Инвентаризация](../../control-plane-go/tests/integration/inventory_test.go)

```powershell
go -C control-plane-go test -count=1 -v -run TestGRPCWithMTLS ./tests/integration
```

## Что добавить в первую очередь

Продолжить базовое укрепление защиты Control Plane. В очереди TLS, веб-сессии, CORS, CSRF и лимиты запросов. [План развития](../../memory-bank/ROADMAP.md)

### Генерация gRPC-кода

Из корня репозитория запустите `bash generate-proto.sh` или `powershell -File generate-proto.ps1`. Нужны `protoc` 31.1, `protoc-gen-go` 1.36.12 и `protoc-gen-go-grpc` 1.6.2 в `PATH`. Оба модуля получают Go-код из одного контракта `agent.v1`. [Исходный контракт](../../control-plane-go/api/proto/agent.proto)
