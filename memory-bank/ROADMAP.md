# Roadmap - План развития AI-DevOps Platform

## 🎯 Принятые решения

| Вопрос | Решение |
|--------|---------||
| Приоритет #1 | Security (TLS, mTLS, Command Security) |
| Языки (i18n) | English, Русский (обязательно) |
| Metrics Backend | VictoriaMetrics |
| CMDB Integration | GLPI |
| Logs Backend | Loki |
| Timeline | 22 недели (~5 месяцев) |

См. детальный план в разделах ниже.

---

## 📋 PHASE 1: SECURITY FIRST ⚠️ CRITICAL

**Срок:** 3 недели
**Статус:** 🔴 NOT STARTED
**Приоритет:** 🔴 CRITICAL - НЕ ЗАПУСКАТЬ В PRODUCTION БЕЗ ЭТОГО!

### Week 1: TLS + mTLS Infrastructure
### Week 2: Command Execution Security
### Week 3: API Security

Детали см. в SECURITY.md

---

## 🏗️ PHASE 2: ARCHITECTURE REFACTORING

**Срок:** 4 недели
**Статус:** 🟡 PLANNED
**Приоритет:** 🟠 HIGH

### Week 4: Pluggable Architecture
### Week 5: Agent Minimization (UNIX Philosophy)
### Week 6: One Port API (8444)
### Week 7: Integration Framework

Детали см. в ARCHITECTURE_REFACTORING.md

---

## 🎨 PHASE 3: FEATURES

**Срок:** 6 недель
**Статус:** 🟢 FUTURE
**Приоритет:** 🟡 MEDIUM

### Week 8-9: i18n (EN + RU)
### Week 10-11: Monitoring (VictoriaMetrics + Loki)
### Week 12: Job Scheduling
### Week 13: User Management Enhancement

---

## 🧪 PHASE 4: TESTING & CI/CD

**Срок:** 2 недели
**Статус:** 🟢 FUTURE
**Приоритет:** 🟡 MEDIUM

### Week 14: E2E Tests
### Week 15: CI/CD Pipeline

---

## 🔌 PHASE 5: INTEGRATIONS

**Срок:** 4 недели
**Статус:** 🟢 FUTURE
**Приоритет:** 🟡 MEDIUM

### Week 16-17: GLPI Integration
### Week 18: Salt/Ansible Integration
### Week 19: Logs & Metrics Optimization

---

## 🚀 PHASE 6: SCALABILITY

**Срок:** 3 недели
**Статус:** 🟢 FUTURE
**Приоритет:** 🟢 LOW

### Week 20: High Availability
### Week 21: Performance Optimization
### Week 22: Production Deployment

---

## 📊 TIMELINE SUMMARY

| Phase | Weeks | Status | Priority |
|-------|-------|--------|----------|
| Phase 1: Security | 3 | 🔴 NOT STARTED | 🔴 CRITICAL |
| Phase 2: Architecture | 4 | 🟡 PLANNED | 🟠 HIGH |
| Phase 3: Features | 6 | 🟢 FUTURE | 🟡 MEDIUM |
| Phase 4: Testing & CI/CD | 2 | 🟢 FUTURE | 🟡 MEDIUM |
| Phase 5: Integrations | 4 | 🟢 FUTURE | 🟡 MEDIUM |
| Phase 6: Scalability | 3 | 🟢 FUTURE | 🟢 LOW |
| **TOTAL** | **22 weeks** (~5 months) | | |

---

## ⚠️ CRITICAL PATH

```
Phase 1 (Security) → BLOCKING for production
    ↓
Phase 2 (Architecture) → BLOCKING for scalability
    ↓
Phase 3, 4, 5 → Can be done in parallel
    ↓
Phase 6 → When traffic grows
```

**Next Action:** Start Phase 1, Week 1 (TLS Infrastructure)
