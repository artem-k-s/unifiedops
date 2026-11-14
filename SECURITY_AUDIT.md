# Security Audit Checklist

## 🔴 CRITICAL (Must Fix Before Production)

- [ ] TLS for all communications
- [ ] mTLS for agent authentication  
- [ ] Command whitelist implemented
- [ ] Unprivileged agent user
- [ ] Complete audit logging

## 🟠 HIGH Priority

- [ ] Rate limiting (API + commands)
- [ ] Input validation middleware
- [ ] API key rotation policy
- [ ] gRPC authentication
- [ ] CSRF protection

## 🟡 MEDIUM Priority

- [ ] 2FA for admin users
- [ ] Session timeout configuration
- [ ] IP whitelist for admin access

## 👉 Status

**Current:** 🔴 NOT PRODUCTION READY

**See:** memory-bank/SECURITY.md for details
