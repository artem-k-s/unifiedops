# Third-party components and delivery obligations

- status: ACTIVE
- applies_to: strategy-2027
- last_verified: 2026-12-25
- owner: delivery
- политика: [docs/LICENSE_POLICY.md](docs/LICENSE_POLICY.md) · гейт: `scripts/e0/checks/B-14/` · проверка E0: B-14

Инвентаризация сторонних компонентов поставки: точные версии, лицензия и класс (`P` — permissive, `C` — copyleft,
`SA` — source-available, `NC` — не-OSI). Это машиночитаемый по контракту файл: гейт B-14 разбирает таблицы §1 и §2 и
**падает**, если зависимость из `go.mod`, образ из `Dockerfile*`/`docker-compose*.yml` или версия отсутствует в
инвентаре, класс запрещён или не совпадает версия/дайджест. Любое изменение версии зависимости или образа требует
обновления этого файла (LICENSE_POLICY §5.1).

Источник данных §1 — фактические файлы `LICENSE` модулей из Go module cache (сканируется офлайн), версии — из
`go.mod`, целостность — из `go.sum`. Источник данных §2 — манифесты поставки: тег и digest зафиксированы в манифестах,
здесь фиксируется префикс digest.

## 1. Go-зависимости

| Component | Version | Digest | License | Class | Scope | Source |
|---|---|---|---|---|---|---|
| `github.com/cenkalti/backoff/v4` | `v4.2.1` | — | MIT | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/github.com/cenkalti/backoff/v4 |
| `github.com/cespare/xxhash/v2` | `v2.3.0` | — | MIT | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/github.com/cespare/xxhash/v2 |
| `github.com/felixge/httpsnoop` | `v1.0.4` | — | MIT | P | control-plane-go (indirect) | https://pkg.go.dev/github.com/felixge/httpsnoop |
| `github.com/go-chi/chi/v5` | `v5.4.0` | — | MIT | P | control-plane-go (direct) | https://pkg.go.dev/github.com/go-chi/chi/v5 |
| `github.com/go-chi/cors` | `v1.2.1` | — | MIT | P | control-plane-go (direct) | https://pkg.go.dev/github.com/go-chi/cors |
| `github.com/go-logr/logr` | `v1.4.4` | — | Apache-2.0 | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/github.com/go-logr/logr |
| `github.com/go-logr/stdr` | `v1.2.2` | — | Apache-2.0 | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/github.com/go-logr/stdr |
| `github.com/go-ole/go-ole` | `v1.2.6` | — | MIT | P | infra-agent-go (indirect) | https://pkg.go.dev/github.com/go-ole/go-ole |
| `github.com/google/uuid` | `v1.6.0` | — | BSD-3-Clause | P | control-plane-go (direct), infra-agent-go (direct) | https://pkg.go.dev/github.com/google/uuid |
| `github.com/gosnmp/gosnmp` | `v1.47.0` | — | BSD-3-Clause | P | infra-agent-go (direct) | https://pkg.go.dev/github.com/gosnmp/gosnmp |
| `github.com/grpc-ecosystem/grpc-gateway/v2` | `v2.29.0` | — | BSD-3-Clause | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/github.com/grpc-ecosystem/grpc-gateway/v2 |
| `github.com/jackc/pgpassfile` | `v1.0.0` | — | MIT | P | control-plane-go (indirect) | https://pkg.go.dev/github.com/jackc/pgpassfile |
| `github.com/jackc/pgservicefile` | `v0.0.0-20240606120523-5a60cdf6a761` | — | MIT | P | control-plane-go (indirect) | https://pkg.go.dev/github.com/jackc/pgservicefile |
| `github.com/jackc/pgx/v5` | `v5.9.0` | — | MIT | P | control-plane-go (direct) | https://pkg.go.dev/github.com/jackc/pgx/v5 |
| `github.com/jackc/puddle/v2` | `v2.2.2` | — | MIT | P | control-plane-go (indirect) | https://pkg.go.dev/github.com/jackc/puddle/v2 |
| `github.com/lufia/plan9stats` | `v0.0.0-20211012122336-39d0f177ccd0` | — | BSD-3-Clause | P | infra-agent-go (indirect) | https://pkg.go.dev/github.com/lufia/plan9stats |
| `github.com/package-url/packageurl-go` | `v0.1.7` | — | MIT | P | control-plane-go (direct) | https://pkg.go.dev/github.com/package-url/packageurl-go |
| `github.com/power-devops/perfstat` | `v0.0.0-20210106213030-5aafc221ea8c` | — | MIT | P | infra-agent-go (indirect) | https://pkg.go.dev/github.com/power-devops/perfstat |
| `github.com/shirou/gopsutil/v3` | `v3.23.11` | — | BSD-3-Clause | P | infra-agent-go (direct) | https://pkg.go.dev/github.com/shirou/gopsutil/v3 |
| `github.com/shoenig/go-m1cpu` | `v0.1.6` | — | MPL-2.0 | P | infra-agent-go (indirect) | https://pkg.go.dev/github.com/shoenig/go-m1cpu |
| `github.com/stretchr/testify` | `v1.12.1` | — | MIT | P | control-plane-go (indirect) | https://pkg.go.dev/github.com/stretchr/testify |
| `github.com/tklauser/go-sysconf` | `v0.3.12` | — | BSD-3-Clause | P | infra-agent-go (indirect) | https://pkg.go.dev/github.com/tklauser/go-sysconf |
| `github.com/tklauser/numcpus` | `v0.6.1` | — | Apache-2.0 | P | infra-agent-go (indirect) | https://pkg.go.dev/github.com/tklauser/numcpus |
| `github.com/vmware/govmomi` | `v0.56.2` | — | Apache-2.0 | P | infra-agent-go (direct) | https://pkg.go.dev/github.com/vmware/govmomi |
| `github.com/yusufpapurcu/wmi` | `v1.2.3` | — | MIT | P | infra-agent-go (indirect) | https://pkg.go.dev/github.com/yusufpapurcu/wmi |
| `go.opentelemetry.io/auto/sdk` | `v1.2.1` | — | Apache-2.0 | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/go.opentelemetry.io/auto/sdk |
| `go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc` | `v0.49.0` | — | Apache-2.0 | P | control-plane-go (direct) | https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc |
| `go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp` | `v0.49.0` | — | Apache-2.0 | P | control-plane-go (direct) | https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp |
| `go.opentelemetry.io/otel` | `v1.45.0` | — | Apache-2.0 | P | control-plane-go (direct), infra-agent-go (direct) | https://pkg.go.dev/go.opentelemetry.io/otel |
| `go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc` | `v1.24.0` | — | Apache-2.0 | P | infra-agent-go (direct) | https://pkg.go.dev/go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc |
| `go.opentelemetry.io/otel/exporters/otlp/otlptrace` | `v1.24.0` | — | Apache-2.0 | P | control-plane-go (direct), infra-agent-go (direct) | https://pkg.go.dev/go.opentelemetry.io/otel/exporters/otlp/otlptrace |
| `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc` | `v1.24.0` | — | Apache-2.0 | P | control-plane-go (direct), infra-agent-go (direct) | https://pkg.go.dev/go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc |
| `go.opentelemetry.io/otel/metric` | `v1.45.0` | — | Apache-2.0 | P | control-plane-go (indirect), infra-agent-go (direct) | https://pkg.go.dev/go.opentelemetry.io/otel/metric |
| `go.opentelemetry.io/otel/sdk` | `v1.45.0` | — | Apache-2.0 | P | control-plane-go (direct), infra-agent-go (direct) | https://pkg.go.dev/go.opentelemetry.io/otel/sdk |
| `go.opentelemetry.io/otel/sdk/metric` | `v1.45.0` | — | Apache-2.0 | P | infra-agent-go (direct) | https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric |
| `go.opentelemetry.io/otel/trace` | `v1.45.0` | — | Apache-2.0 | P | control-plane-go (direct), infra-agent-go (direct) | https://pkg.go.dev/go.opentelemetry.io/otel/trace |
| `go.opentelemetry.io/proto/otlp` | `v1.1.0` | — | Apache-2.0 | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/go.opentelemetry.io/proto/otlp |
| `go.yaml.in/yaml/v3` | `v3.0.6` | — | Apache-2.0 | P | control-plane-go (indirect) | https://pkg.go.dev/go.yaml.in/yaml/v3 |
| `golang.org/x/crypto` | `v0.60.0` | — | BSD-3-Clause | P | control-plane-go (direct) | https://pkg.go.dev/golang.org/x/crypto |
| `golang.org/x/net` | `v0.64.0` | — | BSD-3-Clause | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/golang.org/x/net |
| `golang.org/x/sync` | `v0.25.0` | — | BSD-3-Clause | P | control-plane-go (indirect) | https://pkg.go.dev/golang.org/x/sync |
| `golang.org/x/sys` | `v0.50.0` | — | BSD-3-Clause | P | control-plane-go (indirect), infra-agent-go (direct) | https://pkg.go.dev/golang.org/x/sys |
| `golang.org/x/text` | `v0.44.0` | — | BSD-3-Clause | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/golang.org/x/text |
| `google.golang.org/genproto/googleapis/api` | `v0.0.0-20260817212433-ac3dfec99bb1` | — | Apache-2.0 | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/google.golang.org/genproto/googleapis/api |
| `google.golang.org/genproto/googleapis/rpc` | `v0.0.0-20260817212433-ac3dfec99bb1` | — | Apache-2.0 | P | control-plane-go (indirect), infra-agent-go (indirect) | https://pkg.go.dev/google.golang.org/genproto/googleapis/rpc |
| `google.golang.org/grpc` | `v1.85.0` | — | Apache-2.0 | P | control-plane-go (direct), infra-agent-go (direct) | https://pkg.go.dev/google.golang.org/grpc |
| `google.golang.org/protobuf` | `v1.36.12` | — | BSD-3-Clause | P | control-plane-go (direct), infra-agent-go (direct) | https://pkg.go.dev/google.golang.org/protobuf |
| `gopkg.in/yaml.v3` | `v3.0.1` | — | Apache-2.0 | P | infra-agent-go (direct) | https://pkg.go.dev/gopkg.in/yaml.v3 |

## 2. Образы контейнеров и базовые слои

| Component | Version | Digest | License | Class | Scope | Source |
|---|---|---|---|---|---|---|
| `alpine` | `3.25.1` | `deacde40308b9595` | Alpine Linux (MIT; в базовом слое есть GPL-2.0-компоненты, например BusyBox) | C | runtime base (control-plane-go/Dockerfile:23) | https://gitlab.alpinelinux.org/alpine/aports |
| `golang` | `1.27.5-alpine` | `116c17d8c68fa18f` | Go (BSD-3-Clause) + Alpine base (см. строку alpine) | C | build stage only (control-plane-go/Dockerfile:1) | https://hub.docker.com/_/golang |
| `grafana/grafana` | `12.0.2` | `b5b59bfc7561634c` | AGPL-3.0 | C | monitoring stack (go-deployment/Dockerfile.monitoring:7) | https://github.com/grafana/grafana |
| `grafana/loki` | `3.5.1` | `a74594532eec4cc3` | AGPL-3.0 | C | monitoring stack (go-deployment/docker-compose.monitoring.yml:48) | https://github.com/grafana/loki |
| `jaegertracing/all-in-one` | `1.72.0` | `144b7028db6045b2` | Apache-2.0 | P | tracing (go-deployment/docker-compose.monitoring.yml:76) | https://github.com/jaegertracing/jaeger |
| `otel/opentelemetry-collector-contrib` | `0.128.0` | `1ab0baba0ee3695d` | Apache-2.0 | P | telemetry pipeline (go-deployment/Dockerfile.monitoring:4) | https://github.com/open-telemetry/opentelemetry-collector-contrib |
| `postgres` | `15.20-alpine` | `71280c83ff4f237f` | PostgreSQL License + Alpine base (см. строку alpine) | C | database (go-deployment/Dockerfile.postgres:1) | https://github.com/postgres/postgres |
| `prom/prometheus` | `v3.5.0` | `63805ebb8d2b3920` | Apache-2.0 | P | metrics (go-deployment/Dockerfile.monitoring:1) | https://github.com/prometheus/prometheus |

## 3. Обязанности при поставке

- **Apache-2.0 (сам UnifiedOps и большинство зависимостей):** распространяется `LICENSE`; уведомления об авторстве
  сохраняются, `NOTICE` сторонних компонентов не удаляются.
- **Copyleft (класс C: grafana/loki, grafana/grafana, базовые слои alpine с BusyBox и производные от них):** допустимы
  только как отдельные немодифицированные сервисы/слои; взаимодействие по сети/CLI, без линковки с нашим кодом;
  сохраняются лицензия и уведомления; для бинарной поставки предоставляется **source offer** — точная версия и ссылка
  на исходники (колонка Source §2). Модификация copyleft-компонентов запрещена.
- **Классы SA/NC:** запрещены в поставке (All-in-One) полностью; гейт B-14 блокирует их появление.
- **Точные версии и digest:** все образы пиннятся по `@sha256:` в манифестах; Go-модули — по версии и `h1:`-хэшу в
  `go.sum`.
- **Ограничение офлайн-гейта:** состав пакетов внутри внешних образов (базовые слои, транзитивные компоненты) офлайн
  не проверяется; для релиза он подтверждается SBOM-сканом (Syft/Trivy, `docs/LICENSE_POLICY.md` §5.2) с привязкой к
  digest образа. Отсутствие SBOM для релиза — блокер релиза, а не повод считать гейт пройденным.
- **Проверка при изменении:** при любом изменении версии или добавлении компонента — повторная классификация и
  обновление этого файла вместе с изменением зависимости.
