# Agent Configuration

## gRPC registration and heartbeat

1. Enable TLS and mTLS on Control Plane with `ENABLE_TLS=true` and `ENABLE_MTLS=true`.
2. Issue each agent its own client certificate and private key. Set `ENABLE_MTLS=true`, `CERT_FILE`, `KEY_FILE`, and `CA_FILE` on the agent.
3. In Control Plane Settings, create an API key for the agent's organization. Pass the key to the agent in `AGENT_API_KEY`. Start the agent and approve its pending registration.

Control Plane derives the tenant and organization from the active, unexpired API key. It associates the agent ID with the public key in the verified client certificate. Repeating registration with the same public key and scope preserves the agent ID. A hostname can be shared by multiple agents. Each heartbeat checks the agent ID, public key, and current API key scope before updating the database.

Save the API key when creating it. Control Plane stores its SHA-256 digest and later displays only metadata. An expiration entered in Settings uses UTC. Existing organization keys continue to work after migration `015`. [Database upgrade](../../go-deployment/README.md#upgrading-agent-api-key-storage)

Renewing a certificate with the same key pair preserves the association. An agent using a new key pair enrolls as a new pending record. When upgrading an existing deployment, apply migration `011` before restarting Control Plane and deploy the updated agent. Existing rows and audit history are preserved. Agents without a binding enroll as new pending records and require approval. [Database upgrade](../../go-deployment/README.md#upgrading-agent-enrollment)

## Установка через systemd

Соберите бинарник под архитектуру целевой Linux-машины. Передайте на сервер агента бинарник, каталог `infra-agent-go/deploy`, публичный CA и клиентскую пару этой машины. Выполните на целевой машине:

```bash
sudo bash infra-agent-go/deploy/install-linux.sh ./infra-agent-linux \
  unifiedops.example.internal:9444 ./ca.pem ./client.pem ./client-key.pem
```

Скрипт проверит клиентский сертификат и приватный ключ, запросит ключ организации без вывода на экран и сохранит его в защищённом `/etc/unifiedops-agent/agent.env`. Служба использует mTLS. После первого запуска одобрите агента в **Agents** и дождитесь планового снимка, либо выполните `sudo systemctl restart infra-agent` для немедленной отправки. Логи доступны через `sudo journalctl -u infra-agent -n 100 --no-pager`.

Пример сборки для Linux amd64 на компьютере с Go 1.26+:

```bash
GOOS=linux GOARCH=amd64 go -C infra-agent-go build -o ../bin/infra-agent-linux ./cmd/agent
```

## Host inventory

After gRPC registration, the agent reports its operating system, logical CPU count, and total memory immediately and then every five minutes. It uses the same organization API key and verified mTLS connection as heartbeat. Keep the system clock synchronized. Control Plane rejects reports dated more than five minutes ahead of its clock. [Inventory API](../api/control-plane-rest-api.md#get-agentsidinventory)

The same snapshot includes services visible through `systemctl list-units` on Linux or `Get-Service` on Windows. The report includes the service name, display name, status, type and whether it is enabled. If enumeration fails, the agent still reports the OS and hardware. [Wire contract](../../control-plane-go/api/proto/agent.proto)

Package collection reads `dpkg-query`, RPM, and the Alpine `/lib/apk/db/installed` database on Linux. On Windows it reads the machine-wide uninstall entries in both registry views. Each entry includes its source, name and available version and architecture. Windows uninstall entries do not reliably identify application architecture, so the agent omits it. Package collection runs independently of service collection. Per-user Windows applications and Linux packages managed by other tools are outside this collection.

The same snapshot reports local network interfaces other than loopback. It reads interface names, hardware addresses when available, MTU, administrative state, and IPv4 and IPv6 addresses with prefixes from the operating system. Collection uses local interface metadata.

## Docker inventory on Linux

Pass `-docker-inventory-socket /var/run/docker.sock` when starting an agent that already has access to the local Docker API. Use the actual absolute Unix socket path for a rootless engine. The collector issues GET requests for the engine version and lists of containers and images. It reports running and stopped containers, image IDs, repository tags and available repository digests. If the socket is unavailable, the remaining inventory sections still report normally. [Asset graph](../api/control-plane-rest-api.md#get-agentsidassets)

## VMware vCenter inventory

Configure one agent as the inventory gateway for a vCenter and its organization. Use an account with the vSphere **Read-only** role on the inventory scope the organization should see. Apply the role to child objects if the gateway should collect their data. The agent reads vCenter, ESXi hosts, and virtual machines visible to this account.

| Environment variable | Value |
| --- | --- |
| `UNIFIEDOPS_VMWARE_ENDPOINT` | HTTPS vCenter address, such as `https://vcenter.example.test`. The optional path is `/sdk`. |
| `UNIFIEDOPS_VMWARE_USERNAME` | Login for the read-only account. |
| `UNIFIEDOPS_VMWARE_PASSWORD_FILE` | Local regular file readable by the agent service account. Store the password on one line and restrict permissions. |
| `UNIFIEDOPS_VMWARE_CA_FILE` | PEM-encoded CA for the vCenter connection when its CA is outside the system trust store. |

The endpoint activates VMware collection. Restart the agent after changing the endpoint, username or file paths. The collector reads the password file each cycle. It uses certificate and hostname verification, opens a temporary SDK view, collects the inventory, and ends its session. The agent sends normalized metadata through its normal mTLS connection. The endpoint and credentials stay on the gateway.

Each successful read replaces observations for the gateway's VMware source. A connection, login or collection failure leaves the last observations in the graph with their previous timestamps. The snapshot page shows vCenter version and object counts when the current snapshot includes them. Inventory supports vCenter with at most 4,096 observed hosts and virtual machines and a 1 MiB serialized VMware section. The collector was verified with the govmomi vCenter simulator. [Asset graph and access](../api/control-plane-rest-api.md#get-agentsidassets) · [Migration 020](../../go-deployment/configs/migrations/020_vmware_asset_graph.sql)

## SNMPv3 device inventory

An enrolled agent can collect one explicitly configured SNMP device for its organization. Set up a read-only SNMPv3 user with authentication and privacy (`authPriv`), HMAC-SHA-256 and AES-128. Grant it read access to `sysName`, `sysDescr`, `sysObjectID`, `ifNumber`, `ifIndex` and the interface attributes in IF-MIB. The user must be able to read the full interface index table for the device. `ifName` is optional when `ifDescr` is present.

| Environment variable | Value |
| --- | --- |
| `UNIFIEDOPS_SNMP_TARGET` | One hostname or IP address. UDP port 161 is the default. Use `hostname:port` or `[IPv6]:port` for another port. |
| `UNIFIEDOPS_SNMP_USERNAME` | The read-only SNMPv3 username. |
| `UNIFIEDOPS_SNMP_AUTH_PASSWORD_FILE` | Local regular file with the authentication password. |
| `UNIFIEDOPS_SNMP_PRIV_PASSWORD_FILE` | Local regular file with the privacy password. |

Use passwords of at least eight bytes and restrict both files to the agent service account. Restart the gateway after changing its target, username or file paths. Passwords are read each cycle and stay on the gateway. The collector reads system identification and the interface list, including names, type, MTU, hardware address, and administrative and operational status where available.

An unavailable device, a rejected password, or a difference between the reported interface count and the readable table preserves previous observations. A complete report with zero interfaces retires previous interface assets. The configured collection budget is 12 seconds per attempt, with limits of 4,096 interfaces and 1 MiB for the serialized section. [Asset model](../api/control-plane-rest-api.md#get-agentsidassets) · [Migration 022](../../go-deployment/configs/migrations/022_snmp_asset_graph.sql)

## Configuration File

Location: `/etc/infra-agent/agent.yaml`

## Full Example

```yaml
# ==========================================
# Identity Configuration
# ==========================================
identity:
  tenant_id: ""
  agent_id: ""
  hostname: ""

# ==========================================
# Control Plane Connection
# ==========================================
control_plane:
  endpoint: "https://control-plane.example.com:8443"
  grpc_endpoint: "control-plane.example.com:9443"
  
  tls:
    ca_cert: "/etc/infra-agent/certs/ca.pem"
    client_cert: "/etc/infra-agent/certs/client.pem"
    client_key: "/etc/infra-agent/certs/client-key.pem"
    auto_renew_days: 30
  
  timeout: 30s
  retry_interval: 60s
  heartbeat_interval: 30s

# ==========================================
# Component Management
# ==========================================
components:
  salt_minion:
    enabled: true
    auto_install: true
    config_path: "/etc/salt/minion"
    master: "salt-master.example.com"
    health_check_interval: 60s
    restart_on_failure: true
  
  otel_collector:
    enabled: true
    auto_install: true
    config_path: "/etc/otelcol/config.yaml"
    exporters:
      prometheus:
        endpoint: "http://prometheus.example.com:9090"
      loki:
        endpoint: "http://loki.example.com:3100"
    health_check_interval: 60s
  
  glpi_agent:
    enabled: true
    auto_install: true
    config_path: "/etc/glpi-agent/agent.cfg"
    server: "https://glpi.example.com"
    inventory_interval: 3600s

# ==========================================
# Inventory Collection
# ==========================================
inventory:
  collection_interval: 3600s
  collectors:
    - hardware
    - os
    - network
    - packages
    - services

# ==========================================
# Logging
# ==========================================
logging:
  level: info
  format: json
  output: /var/log/infra-agent/agent.log
  max_size_mb: 100
  max_backups: 5
  max_age_days: 30

# ==========================================
# Local Storage
# ==========================================
storage:
  data_dir: /var/lib/infra-agent
  cache_dir: /var/lib/infra-agent/cache
  certs_dir: /etc/infra-agent/certs

# ==========================================
# Security
# ==========================================
security:
  allowed_job_types:
    - salt.cmd.run
    - salt.service.restart
    - salt.pkg.install
    - salt.state.apply
    - inventory.refresh

# ==========================================
# Metadata & Tags
# ==========================================


---

## Minimal Example

Минимальная рабочая конфигурация:

```yaml
control_plane:
  endpoint: "https://control-plane.example.com:8443"
  grpc_endpoint: "control-plane.example.com:9443"
  
  tls:
    ca_cert: "/etc/infra-agent/certs/ca.pem"

components:
  salt_minion:
    enabled: true
    auto_install: true
    master: "salt-master.example.com"
  
  otel_collector:
    enabled: false
  
  glpi_agent:
    enabled: false

logging:
  level: info
  output: /var/log/infra-agent/agent.log
```

---

## Environment Variables

Configuration можно переопределить через environment variables:

```bash
# Control Plane
INFRA_AGENT_CONTROL_PLANE_ENDPOINT="https://control-plane.example.com:8443"
INFRA_AGENT_CONTROL_PLANE_GRPC_ENDPOINT="control-plane.example.com:9443"

# TLS
INFRA_AGENT_TLS_CA_CERT="/etc/infra-agent/certs/ca.pem"
INFRA_AGENT_TLS_CLIENT_CERT="/etc/infra-agent/certs/client.pem"
INFRA_AGENT_TLS_CLIENT_KEY="/etc/infra-agent/certs/client-key.pem"

# Logging
INFRA_AGENT_LOG_LEVEL="debug"
INFRA_AGENT_LOG_FORMAT="json"
```

---

## Configuration Validation

Проверить конфигурацию:

```bash
infra-agent config validate --config /etc/infra-agent/agent.yaml
```

## Configuration Reload

Перезагрузить конфигурацию без перезапуска:

```bash
infra-agent config reload
# или
systemctl reload infra-agent
```

metadata:
  datacenter: "dc1"
  environment: "production"

tags:
  - production
  - web
```


## Перезапуск служб systemd

Linux-агент начинает опрашивать Control Plane каждые 15 секунд, если задан `AGENT_SERVICE_RESTART_PUBLIC_KEY_FILE` с закреплённым публичным ключом Ed25519 в PEM SPKI. Также задайте `AGENT_SERVICE_RESTART_TENANT_ID`, `AGENT_SERVICE_RESTART_ORGANIZATION_ID`, `AGENT_SERVICE_RESTART_ALLOWED_UNITS` со списком точных unit-имён через запятую и `AGENT_SERVICE_RESTART_REPLAY_DIRECTORY` с абсолютным путём к каталогу `0700` пользователя агента. Системные права должны разрешать этому пользователю перезапуск только этих служб. Для первой проверки используйте одноразовую тестовую службу.

Control Plane выдаёт задание один раз и записывает результат по mTLS. При потере ответа выдачи или завершении процесса между запуском systemd и отчётом оператору нужно проверить фактическое состояние службы перед созданием нового запроса. [Порядок настройки Control Plane](../../go-deployment/README.md#запросы-перезапуска-служб)
