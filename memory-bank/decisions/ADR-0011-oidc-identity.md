# ADR-0011: OIDC-First Identity

- Status: Proposed; implementation pending
- Date: 2026-12-25

## Context

The existing product implements local authentication, sessions and RBAC. Building an identity provider, MFA,
WebAuthn and federation in-house would duplicate a mature category and increase the attack surface.

## Decision

- **OIDC is the mandatory integration standard** for human identity. Local authentication remains only as a
  break-glass path.
- **Keycloak is the recommended default IdP in the managed offering**, but it is replaceable: any OIDC provider
  (external IdP, Authentik, AD bridge) must work without changes to UnifiedOps business logic.
- Responsibility split: IdP authenticates and enforces MFA; UnifiedOps applies application RBAC; each third-party
  product applies its own native permissions.
- **MFA is mandatory before real operation**, independent of the chosen IdP. Step-up authentication is required for
  high-risk operations (terminal, permission changes, software installation).
- User and group lifecycle is managed through the IdP (Admin API / OIDC claims), not duplicated in UnifiedOps.
- Break-glass administrator: local account, offline credentials, restricted network path, full audit.

## Consequences

- Existing session/RBAC code is retained as application authorization, not as an identity provider.
- Isolation between organisations continues to be enforced in UnifiedOps and in native product scopes; OIDC
  realms/groups are a mapping mechanism, not a security boundary by themselves.
- E0 must prove login + MFA through Keycloak and a switch to a second OIDC provider without code changes.
