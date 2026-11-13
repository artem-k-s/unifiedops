# Agent Configuration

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
