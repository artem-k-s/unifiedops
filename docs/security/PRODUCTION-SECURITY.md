# Production Security Hardening Guide

## 🔒 Безопасность облачного развертывания

### Настройки Control Plane

- `PRODUCTION=true` требует HTTPS и gRPC mTLS при старте. Ответы HTTPS передают HSTS на один год для текущего хоста.
- `CORS_ALLOWED_ORIGINS` принимает адреса источников через запятую. Укажите схему, хост и при необходимости порт. Пустое значение подходит для стандартного интерфейса Control Plane на том же origin.
- HTTPS-сессии выдают cookie `Secure`, `HttpOnly` и `SameSite=Lax`. Браузерные запросы на изменение проверяются по Fetch Metadata и Origin. Выход из сессии выполняется через `POST /logout`.
- Вход принимает до 20 попыток в минуту с IP непосредственного TCP-клиента на один экземпляр Control Plane. При достижении лимита сервер возвращает `429` с `Retry-After`. Форма входа ограничена 16 КиБ. При развертывании за прокси его лимит может дополнительно учитывать адрес клиента.

- В первой установке администратор создаётся локальной командой `bootstrap-admin`. Пароль передаётся по стандартному вводу. Миграция `017` отключает оставшуюся учётную запись с прежним предустановленным паролем и завершает её сессии. [Первичная настройка](../../go-deployment/README.md#creating-the-first-administrator)

[Пример окружения](../../.env.example) · [Проверки авторизации](../development/TEST_PLAN.md)

---

## 1. Network Security

### Firewall Rules

**Control Plane (облачный сервер)**:

```bash
# Входящие соединения
ALLOW 9443/tcp FROM agent_networks  # gRPC (mTLS только)
ALLOW 8443/tcp FROM admin_ips      # REST API (HTTPS только)
ALLOW 22/tcp FROM bastion_ip       # SSH только с bastion
DENY 0.0.0.0/0                     # Запретить все остальное

# Исходящие
ALLOW 443/tcp TO anywhere          # Для интеграций
DENY 0.0.0.0/0                     # Запретить остальное
```

**Рекомендации**:
- ✅ Security Groups (AWS) / Firewall Rules (GCP) / NSG (Azure)
- ✅ Whitelist только известные IP агентов
- ✅ VPN для административного доступа
- ✅ НЕ открывать PostgreSQL/Redis наружу

### DDoS Protection

- AWS Shield / GCP Cloud Armor / Azure DDoS Protection
- Rate limiting на Load Balancer
- WAF для API endpoints

---

## 2. Agent Authentication (mTLS)

### Почему mTLS безопасен

1. **Двусторонняя аутентификация** - проверка и клиента, и сервера
2. **Невозможно подделать** - приватный ключ не покидает агента
3. **Автоматическая ротация** - каждые 90 дней
4. **Certificate pinning** - проверка сертификата сервера

### Процесс регистрации

```
1. Admin → генерирует одноразовый token
2. Agent → генерирует приватный ключ RSA 4096 (локально!)
3. Agent → создает CSR и отправляет с token
4. Control Plane → проверяет token, сохраняет CSR
5. Admin → утверждает агента (проверяет hostname, IP)
6. Control Plane → подписывает CSR своим CA
7. Agent → получает signed certificate
8. Все соединения → через mTLS
```

### Защита от атак

❌ **MITM**: Невозможен (mTLS)  
❌ **Replay Attack**: Timestamp + nonce  
❌ **Certificate Theft**: Приватный ключ не передается  
❌ **Rogue Agent**: Требуется admin approval  
❌ **Token Reuse**: Одноразовый token  

---

## 3. Data Encryption

### In Transit (TLS 1.3)

```yaml
tls:
  min_version: "1.3"
  cipher_suites:
    - TLS_AES_256_GCM_SHA384
    - TLS_CHACHA20_POLY1305_SHA256
```

### At Rest (AES-256-GCM)

**Application Level**:
```go
// Encryption key 32 bytes
encryptionKey := os.Getenv("ENCRYPTION_KEY")
ciphertext := AES256GCMEncrypt(plaintext, encryptionKey)
```

---

## 4. Access Control

### Multi-Factor Authentication

```yaml
mfa:
  enabled: true
  required_for_roles: [admin, operator]
  methods:
    - totp      # Google Authenticator
    - webauthn  # YubiKey
```

### RBAC

- **admin** - полный доступ
- **operator** - управление агентами и jobs
- **viewer** - только чтение

---

## 5. Security Monitoring

```yaml
alerts:
  - HighFailedLoginRate: > 10 per 5min
  - UnauthorizedAPIAccess: > 20 per 5min (→ block IP)
  - CertificateExpiring: < 7 days (→ auto-renew)
```

---

## 6. Security Checklist

### Pre-Production

- [ ] Firewall настроен
- [ ] TLS 1.3 включен
- [ ] mTLS для агентов
- [ ] MFA для админов
- [ ] Secrets в secrets manager
- [ ] Database encryption
- [ ] Audit logging
- [ ] Monitoring configured

### Regular

**Weekly**:
- [ ] Review audit logs
- [ ] Check certificates
- [ ] Apply security updates

**Monthly**:
- [ ] Security audit
- [ ] Penetration testing
- [ ] Rotate API keys

---

## 7. Incident Response

### Компрометация агента

```bash
# 1. Отозвать сертификат
POST /api/v1/agents/{id}/revoke-cert

# 2. Заблокировать
PUT /api/v1/agents/{id} -d '{"status": "blocked"}'

# 3. Проверить логи
GET /api/v1/audit-log?agent_id={id}

# 4. Переиссуить сертификат
POST /api/v1/agents/{id}/reissue-cert
```

### Компрометация Control Plane

```bash
# 1. Изоляция
sudo ufw deny incoming

# 2. Snapshot
aws ec2 create-snapshot

# 3. Восстановление из backup

# 4. Ротация всех секретов
```

---

**Прототип будет включать все эти меры безопасности!**
