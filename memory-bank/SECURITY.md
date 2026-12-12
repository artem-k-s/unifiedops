# Security Baseline & Backlog

[UO-0258](../go-deployment/PILOT.md) разделяет доступ приложения и владельца БД, закрепляет digest образов и использует список разрешённых файлов для исходного архива. Проверьте права на каталоги секретов, подлинность источника резервных копий и журнал отзыва перед переключением на восстановленную БД.

Актуальная [модель угроз и регрессия UO-0257](../docs/engineering-foundation/UO-0257.md) учитывает ограничения прокси и проверку срока цепочки при каждом агентском RPC. Миграция 026 добавляет постоянный список отозванных SPKI и аудит ротации. Старые бессрочные ключи нужно заменить до пилота.

**Статус:** BLOCKED for production use until critical findings are addressed and verified.

На 7 декабря 2026 года произвольное исполнение команд в агенте отключено, старые REST-маршруты записи закрыты, ключ по умолчанию удалён. Работает привязка ключа организации и клиентского сертификата к агенту. Для промышленной эксплуатации остаются проверки учётных данных, контура развёртывания, жизненного цикла сертификатов, лимитов API и полноты аудита. [Актуальные задачи](../docs/NEXT_STEPS.md) · [Карта возможностей](../docs/FEATURES.md)

## Защита Control Plane, 2026-12-05

Реализованы требования TLS и mTLS в production, Secure-cookie по HTTPS, точный список CORS, защита браузерных запросов от CSRF и лимиты входа. Режим разработки сохраняет настраиваемый транспорт. [Настройки Control Plane](../docs/security/PRODUCTION-SECURITY.md#настройки-control-plane)

## UO-0257 tenant isolation

Первый пакет слит в [PR #3](https://github.com/artem-k-s/unifiedops/pull/3). SQL ограничивает изменения и архивирование организаций, операции с членством и связанные действия в настройках тенантом из сессии. Чтение членства за пределами тенанта возвращает пустой список. Запись недоступного или отсутствующего членства возвращает `404`. Формы сохраняют прежние ответы об ошибках. Исторические межтенантные строки членства исключены из выдачи и проверок доступа, миграция данных в этом пакете не предусмотрена.

Приёмка многотенантного production проводится по критериям Phase 2.5. UO-0257 закрыта после [PR #31](https://github.com/artem-k-s/unifiedops/pull/31) и приёмки владельцем.

## 1. Выводы исходного аудита
### Critical
- `infra-agent-go/internal/executor/executor.go` выполняет произвольные строки через `sh -c` / PowerShell `-Command`.
- `infra-agent-go/internal/commands/processor.go` использует hardcoded fallback API key, если переменная окружения отсутствует.
- gRPC `Register` назначает fixed default tenant и ищет существующего агента по hostname без tenant scope.
- В просмотренной реализации gRPC server не видно application-level authz interceptor для AgentService; mTLS transport сам по себе не устанавливает per-agent resource authorization.
- Legacy Agent command polling использует `http.DefaultClient` без выделенной timeout/TLS policy в просмотренном processor.

### High
- TLS/mTLS могут быть отключены default config.
- Session cookie имеет `Secure: false`.
- CORS разрешает `*`.
- Compose содержит inline credentials/placeholders, mutable `latest` tags, опубликованные порты и Portainer с Docker socket.
- Архив включает `.env`, private PEM keys и executable binaries, хотя эти локальные файлы не были в Git tracked-file list.
- Несколько мест хранения миграций.

Эти findings требуют проверки в реальном deployment. Если private key/credential использовался вне disposable test environment — считать раскрытым и ротировать.

## 2. Немедленные действия
1. Определить назначение `.env` и PEM keys из архива.
2. Если использовались в реальной среде — revoke/rotate.
3. При необходимости ротировать DB passwords, API keys, JWT/session secrets.
4. Убрать локальные секреты/бинарники из будущих архивов.
5. Настроить archive allowlist: `.gitignore` не мешает custom ZIP включать ignored files.
6. Если секреты когда-либо попали в Git history — сначала rotate, затем согласованно чистить историю.

## 3. Требования из исходного аудита
- Заменить произвольный shell execution typed allowlisted operations или отключить endpoint.
- Удалить default agent key fallback.
- Спроектировать secure enrollment, certificate-to-agent binding, rotation/revocation.
- Добавить gRPC authn/authz interceptors и tenant/resource authorization.
- Привязать registration к enrollment token/tenant/org, а не hostname.
- Enforce TLS в production config.
- Secure cookie + CSRF, ограниченный CORS, rate limits, body limits.
- Полный аудит privileged actions и secret access.
- Security tests и threat model для Agent/Control Plane/Gateway/providers.

## 4. Threat model
Защищаться от compromised agent, stolen API key/certificate, malicious authenticated employee, over-privileged admin, compromised provider credentials, unsafe AI proposal, cross-tenant access, replayed jobs, secret leakage и supply-chain compromise.

## 5. Security invariants
Default deny; least privilege; explicit target scope; no secrets in logs; no arbitrary LLM shell; approval for high-impact actions; attributable audit; safe behavior on Control Plane outage; recovery independent of primary IdP; tested restore.
