# ADR-0014: Platform Self-Management and Independent Emergency Contour

- Status: Proposed; implementation pending
- Date: 2026-12-25

## Context

A management platform that cannot monitor, back up or audit itself will fail silently. Using a separate toolchain for
the platform itself would duplicate work and drift from what customers receive.

## Decision

- UnifiedOps manages itself through the same providers it offers: a dedicated internal organisation
  (`unifiedops-internal`) covers availability monitoring, telemetry, SIEM, vulnerability scanning, configuration
  checks, identity/MFA, secrets, backups, documentation, service desk and audit.
- No dedicated subsystems are built only for self-management.
- Cyclic dependencies are broken: the platform must not depend on itself to detect its own unavailability.
- **Independent emergency contour (outside UnifiedOps) is mandatory**: external uptime monitor, off-site encrypted
  backups, separate notification channel, local break-glass administrator with offline credentials, and a printable
  recovery runbook.
- Recovery of the platform (PostgreSQL, configuration, secrets, PKI, documentation) is exercised regularly, not only
  documented.

## Consequences

- Self-management is the first real customer of the integration layer and a continuous smoke test.
- The emergency contour is verified during acceptance; its absence blocks production admission.
- Platform alerts must not be routed exclusively through components that the platform itself runs.
