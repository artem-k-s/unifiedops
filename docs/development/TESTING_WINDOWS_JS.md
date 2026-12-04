# Тестирование UnifiedOps на JavaScript в Windows 11

На Windows 11 доступны 12 HTTP-проверок на Node.js 24, браузерный сценарий Playwright в Edge и Go-тесты. Пять базовых HTTP-проверок можно запустить на работающем стенде. Остальные используют синтетические записи из временной PostgreSQL. [Документация `node:test`](https://nodejs.org/docs/latest-v24.x/api/test.html)

## Полный прогон одной командой

Понадобятся Node.js 24, Go 1.27, Git for Windows и запущенный Docker Desktop с Linux engine. Из корня репозитория запустите:

```powershell
powershell.exe -NoProfile -ExecutionPolicy RemoteSigned -File .\tests\test-windows.ps1
```

Скрипт подготовит тестовые сертификаты при первом запуске, поднимет PostgreSQL с новым паролем, запустит Go-тесты и 12 HTTP-проверок через HTTPS. Control Plane слушает локальные порты `18444` и `19444`. После прогона скрипт остановит созданный сервер и удалит временную БД. Логи остаются в `tmp/windows-tests-*`. `RemoteSigned` применяется к запущенному процессу PowerShell. [Скрипт прогона](../../tests/test-windows.ps1) · [Документация PowerShell](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_execution_policies)

Для прогона с браузером установите зависимости из lock-файла и добавьте `-Browser`. Playwright использует уже установленный Microsoft Edge. Браузеру нужен доступ к CDN, откуда шаблоны загружают Alpine.js и Bootstrap. Тестовый сертификат разрешается в контексте Edge при запуске на `127.0.0.1`. [Документация Playwright о браузерах](https://playwright.dev/docs/browsers)

```powershell
npm.cmd ci --prefix .\tests\js\browser
powershell.exe -NoProfile -ExecutionPolicy RemoteSigned -File .\tests\test-windows.ps1 -Browser
```

## Запуск на работающем стенде

Выполните из корня репозитория в PowerShell. Если ваш стенд использует другой адрес или CA, укажите его значения. Порт `8444` и HTTPS соответствуют текущей конфигурации Compose.

```powershell
node --version
$env:UNIFIEDOPS_BASE_URL = 'https://localhost:8444'
$env:NODE_EXTRA_CA_CERTS = (Resolve-Path -LiteralPath 'pki/ca/ca.pem').Path
node --test tests/js/smoke/control-plane.test.mjs
```

`NODE_EXTRA_CA_CERTS` нужен для частного CA стенда. Укажите публичный сертификат CA в формате PEM до запуска `node`. Имя или IP в URL должны входить в SAN серверного сертификата. [Документация Node.js о дополнительных CA](https://nodejs.org/api/cli.html#node_extra_ca_certsfile)

Успешный прогон выводит `tests 5`, `pass 5`, `fail 0` и возвращает код `0`. Для повторного запуска только `/health` задайте фильтр по имени теста.

```powershell
node --test --test-name-pattern='GET /health' tests/js/smoke/control-plane.test.mjs
```

## Локальный стенд с чистой PostgreSQL

Понадобятся Docker Desktop с запущенным Linux engine, Go 1.27 и локальные TLS-сертификаты. PostgreSQL и Control Plane используют `127.0.0.1`. Для HTTP-проверок достаточно этих двух сервисов.

Из корня репозитория проверьте наличие `pki/ca/ca.pem`, `pki/server/server.pem` и `pki/server/server-key.pem`. Если локального комплекта ещё нет, запустите скрипт генерации из `pki` с установленными `cfssl` и `cfssljson`. [Руководство PKI](../../pki/README.md) · [PowerShell-скрипт](../../pki/generate-certs.ps1)

### Окно 1. База и Control Plane

Из корня репозитория запустите PostgreSQL. Роль `aidevops` нужна скрипту `init-db.sql`. Пароль создаётся для этого контейнера, а его данные удаляются при остановке контейнера.

```powershell
go version
docker info --format '{{.ServerVersion}}'

$env:POSTGRES_PASSWORD = [guid]::NewGuid().ToString('N')
$initSql = (Resolve-Path -LiteralPath 'go-deployment/configs/init-db.sql').Path
docker run --detach --rm --name unifiedops-js-postgres `
  --env POSTGRES_USER=aidevops --env POSTGRES_DB=unifiedops_js --env POSTGRES_PASSWORD `
  --publish 127.0.0.1:15434:5432 `
  --mount "type=bind,source=$initSql,target=/docker-entrypoint-initdb.d/init-db.sql,readonly" `
  postgres:15-alpine
if ($LASTEXITCODE -ne 0) { throw 'Не удалось запустить тестовую PostgreSQL.' }

docker exec unifiedops-js-postgres pg_isready -h 127.0.0.1 -U aidevops -d unifiedops_js
```

Дождитесь `accepting connections`. Если проверка ещё не проходит, повторите `pg_isready` или проверьте `docker logs unifiedops-js-postgres`. Затем в том же окне задайте настройки, соберите сервер и запустите его из каталога `control-plane-go`, откуда он загружает HTML-шаблоны.

```powershell
$env:DATABASE_URL = 'postgresql://aidevops:{0}@127.0.0.1:15434/unifiedops_js?sslmode=disable' -f $env:POSTGRES_PASSWORD
$env:LISTEN_HOST = '127.0.0.1'
$env:HTTP_PORT = '18444'
$env:GRPC_PORT = '19444'
$env:ENABLE_OTEL = 'false'
$env:ENABLE_TLS = 'true'
$env:ENABLE_MTLS = 'true'
$env:TLS_CERT_FILE = (Resolve-Path -LiteralPath 'pki/server/server.pem').Path
$env:TLS_KEY_FILE = (Resolve-Path -LiteralPath 'pki/server/server-key.pem').Path
$env:TLS_CA_FILE = (Resolve-Path -LiteralPath 'pki/ca/ca.pem').Path

Push-Location .\control-plane-go
go build -buildvcs=false -o ..\tmp\unifiedops-js-control-plane.exe ./cmd/server
if ($LASTEXITCODE -eq 0) {
    & ..\tmp\unifiedops-js-control-plane.exe
}
Pop-Location
```

### Окно 2. JavaScript-тесты

Откройте второе окно PowerShell в корне репозитория и запустите набор по адресу нового стенда.

```powershell
$env:UNIFIEDOPS_BASE_URL = 'https://127.0.0.1:18444'
$env:NODE_EXTRA_CA_CERTS = (Resolve-Path -LiteralPath 'pki/ca/ca.pem').Path
node --test tests/js/smoke/control-plane.test.mjs
```

### Проверки входа и прав

Во втором окне PowerShell загрузите синтетические записи в одноразовую БД `unifiedops_js`. Скрипт создаёт два tenant, три организации и тестовые учётные записи. PowerShell генерирует случайный пароль для этого прогона, а скрипт сохраняет его хеши через `pgcrypto`. Повторная загрузка обновляет пароли тестовых учётных записей. [Тестовые данные](../../tests/js/integration/fixtures.sql) · [Документация `pgcrypto`](https://www.postgresql.org/docs/15/pgcrypto.html)

```powershell
$env:UNIFIEDOPS_TEST_PASSWORD = [guid]::NewGuid().ToString('N')
Get-Content -Raw -LiteralPath 'tests/js/integration/fixtures.sql' |
    docker exec -i --env UNIFIEDOPS_TEST_PASSWORD unifiedops-js-postgres psql -X -U aidevops -d unifiedops_js -f -
if ($LASTEXITCODE -ne 0) { throw 'Не удалось загрузить тестовые данные.' }

node --test tests/js/smoke/control-plane.test.mjs tests/js/integration/session.test.mjs
```

Ожидаемый результат обоих наборов — `tests 12`, `pass 12`, `fail 0`. После прогона уберите `UNIFIEDOPS_TEST_PASSWORD` из второго окна командой `Remove-Item Env:UNIFIEDOPS_TEST_PASSWORD`.

### Остановка стенда

Остановите Control Plane через `Ctrl+C` в первом окне. Там же остановите созданный контейнер и уберите из окружения пароль и строку подключения.

```powershell
docker stop unifiedops-js-postgres
Remove-Item Env:POSTGRES_PASSWORD, Env:DATABASE_URL
```

## Диагностика

| Симптом | Что проверить |
| --- | --- |
| `fetch failed`, причина `ECONNREFUSED` | Control Plane запущен, адрес и порт совпадают с `UNIFIEDOPS_BASE_URL`. |
| Ошибка проверки TLS | Проверьте путь `NODE_EXTRA_CA_CERTS`, срок действия сертификата и SAN. |
| `GET /login` возвращает `500` | Запустите Go-сервер из `control-plane-go`, где находится `templates/pages/login.html`. |
| Docker сообщает `permission denied` | В том же PowerShell проверьте `docker info`. У пользователя должен быть доступ к Docker Desktop. |
| Ошибка привязки порта | Проверьте `15434`, `18444` и `19444`. При смене порта обновите соответствующие переменные подключения. |

[План покрытия и правила написания тестов](TEST_PLAN.md)
