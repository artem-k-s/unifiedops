# HTTPS и mTLS в UnifiedOps

Для локальной установки выполните из корня репозитория `bash pki/generate-certs.sh`. В Windows можно запустить `.\pki\generate-certs.ps1` из PowerShell с установленным Git for Windows. Скрипт использует OpenSSL, генерирует отдельный CA установки и отказывается перезаписывать существующие сертификаты или ключи.

## Адрес удалённого сервера

Сертификат должен содержать в SAN именно DNS-имя или IP, по которому к серверу обращаются браузер и агент. Например:

```bash
bash pki/generate-certs.sh DNS:localhost,IP:127.0.0.1,DNS:unifiedops.example.internal,IP:192.0.2.10
```

Замените примеры адресов своими. В `.env` укажите IP интерфейса сервера в `UNIFIEDOPS_BIND_ADDRESS`. Клиенты используют соответствующий адрес или DNS-имя и опубликованные порты, по умолчанию HTTPS `8444` и gRPC `9444`.

## Файлы установки

| Файл | Назначение |
| --- | --- |
| `pki/ca/ca.pem` | Публичный CA для браузера, Control Plane и агентов |
| `pki/ca/ca-key.pem` | Приватный ключ CA для выпуска сертификатов. Хранится отдельно от работающих сервисов |
| `pki/server/server.pem`, `server-key.pem` | Сертификат и ключ Control Plane |
| `pki/clients/agent.pem`, `agent-key.pem` | Сертификат и ключ первого агента |

Для следующего агента выполните `bash pki/generate-certs.sh --client workstation-02`. Этой машине нужны публичный CA, собственный клиентский сертификат и ключ, а также ключ организации, выданный в интерфейсе Control Plane. Для запуска с PKI вне репозитория задайте абсолютный путь в `UNIFIEDOPS_PKI_DIR` в окружении скрипта и в файле Compose `.env`.

```bash
curl --cacert pki/ca/ca.pem https://localhost:8444/health
openssl verify -purpose sslclient -CAfile pki/ca/ca.pem pki/clients/agent.pem
```

[Быстрый старт](QUICKSTART.md) · [Настройка агента](docs/agent/configuration.md) · [Режим эксплуатации](docs/security/PRODUCTION-SECURITY.md#настройки-control-plane)
