# Быстрый старт UnifiedOps

Перед установкой или обновлением проверьте [подпись, версию и SHA выпуска](docs/releases/README.md). [История изменений](CHANGELOG.md). Автообновление агентов отключено.

Для первого клиента используйте [установку Pilot 0.1](go-deployment/PILOT.md) с отдельным Compose, закрытой PostgreSQL 15, файловыми секретами, зашифрованными копиями на удалённом томе и проверкой миграции 026.

Этот сценарий запускает PostgreSQL и Control Plane на одном компьютере, затем подключает одного агента. Команды выполняйте из корня репозитория в Bash. На Windows используйте Docker Desktop в режиме Linux containers и Git Bash. Для сервера нужны Docker Compose v2, OpenSSL 1.1.1+ и curl. Для сборки агента нужен Go 1.26+.

## 1. Подготовьте окружение и сертификаты

```bash
docker info --format '{{.ServerVersion}}'
docker compose version
```

Для новой установки сохраните пароль PostgreSQL в `.env`. В Bash блок ниже создаёт файл только при его отсутствии. Для действующей установки используйте её текущий пароль и проверьте [порядок обновления](go-deployment/README.md#схема-postgresql-и-порядок-обновления).

```bash
if [ ! -e .env ]; then
  (umask 077; set -C; printf 'UNIFIEDOPS_DB_PASSWORD=%s\n' "$(openssl rand -hex 32)" > .env)
fi
bash pki/generate-certs.sh
```

При повторном запуске используйте сгенерированный комплект PKI. Если сервер и агент на разных компьютерах, до первого запуска задайте адрес сервера в `UNIFIEDOPS_BIND_ADDRESS` в `.env` и выпустите сертификат с соответствующим DNS-именем или IP. [Примеры TLS](TLS_SETUP.md)

## 2. Запустите сервер

```bash
docker compose --env-file .env -f go-deployment/docker-compose.yml config --quiet
docker compose --env-file .env -f go-deployment/docker-compose.yml up -d --build --wait
curl --fail --retry 5 --retry-connrefused --cacert pki/ca/ca.pem https://localhost:8444/ready
```

Ожидаемый результат — HTTP 200 и поле `"status":"ready"`. Если проверка не прошла, посмотрите [диагностику по этапам](go-deployment/README.md#диагностика).

## 3. Создайте первого администратора

Новая установка создаёт одну начальную организацию — **Default Organization**. Инициализация запускается для пустого тома PostgreSQL. Организации в уже существующей БД сохраняются.

```bash
read -rs -p 'Пароль администратора (16–72 байта): ' admin_password
printf '\n'
printf '%s\n' "$admin_password" | docker compose --env-file .env -f go-deployment/docker-compose.yml exec -T control-plane \
  ./control-plane bootstrap-admin -username initial-admin -email admin@example.com
unset admin_password
```

Добавьте публичный CA установки `pki/ca/ca.pem` в доверенные сертификаты браузера или ОС. Откройте `https://localhost:8444/login`, войдите и выберите или создайте организацию в **Settings → Organizations**. Через **Settings → API Keys** выдайте ключ для этой организации и сохраните его на стороне агента.

## 4. Подключите агента и проверьте каталог

Linux и macOS, из корня репозитория:

```bash
go -C infra-agent-go build -o ../bin/infra-agent ./cmd/agent
read -rs -p 'Ключ организации: ' AGENT_API_KEY; printf '\n'
export AGENT_API_KEY
./bin/infra-agent -grpc localhost:9444 -enable-otel=false -enable-mtls \
  -ca pki/ca/ca.pem -cert pki/clients/agent.pem -key pki/clients/agent-key.pem
```

Windows, PowerShell из корня репозитория:

```powershell
go -C infra-agent-go build -o ../bin/infra-agent.exe ./cmd/agent
$credential = [PSCredential]::new('agent', (Read-Host 'Ключ организации' -AsSecureString))
$env:AGENT_API_KEY = $credential.GetNetworkCredential().Password
Remove-Variable credential
.\bin\infra-agent.exe -grpc localhost:9444 -enable-otel=false -enable-mtls -ca pki/ca/ca.pem -cert pki/clients/agent.pem -key pki/clients/agent-key.pem
```

Откройте **Agents** и одобрите агента со статусом **Pending**. Для немедленной отправки первого снимка перезапустите агент. При работающем агенте следующий плановый снимок приходит в течение пяти минут. В карточке агента откройте **Inventory**, затем проверьте хост в **Assets**.

Для дополнительных машин создавайте отдельные клиентские сертификаты через `bash pki/generate-certs.sh --client ИМЯ` с именем из латинских букв, цифр, точек, дефисов и подчёркиваний. Передавайте агенту только публичный CA, его сертификат и его приватный ключ. [Установка агента через systemd](docs/agent/configuration.md#установка-через-systemd)

[Развёртывание и мониторинг](go-deployment/README.md) · [Резервное копирование](docs/database/backup-restore.md)
