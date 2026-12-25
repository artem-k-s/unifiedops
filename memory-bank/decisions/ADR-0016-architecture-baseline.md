# ADR-0016: Architecture Baseline 2026-12 (Thin Core + Open Source Components)

- Status: Accepted (owner approval, 2026-12-25); versions and compatibility require E0
- Date: 2026-12-25
- Supersedes: none
- Related: ADR-0009…0015, `docs/ARCHITECTURE_BASELINE.md`

## Context

UnifiedOps is an on-prem-first platform for SMB/MSP that must unite existing open-source products behind one
interface. A reuse analysis (evidence: `docs/analysis/reuse-2026-12/`) evaluated ready application platforms,
integration/workflow engines, declarative composition tools, connectors, SDKs and libraries. The owner approved the
direction: keep the existing Go core, reuse libraries and products, avoid a mandatory integration engine on the first
useful version, and package the product declaratively.

## Decision

1. **Variant E — thin core + open-source components.** The core owns organisations, application RBAC, policies,
   audit, canonical identifiers, object links, approvals, provider registry and cross-system operations. Products own
   their own data and execution.
2. **Existing Go core is preserved**: tenant scoping, agent identity (mTLS/SPKI), atomic idempotent ingest,
   append-only audit schema, release mechanics. No rewrite.
3. **Queue and periodic jobs use River on PostgreSQL.** No separate message broker without proven need. Human
   approvals, state and compensation remain core code.
4. **Ready SDKs and generated clients are preferred** (`oapi-codegen` where an OpenAPI exists); manual adapters where
   no specification exists.
5. **No mandatory integration/workflow engine on V1.** Kestra, Temporal and similar products are candidates, not
   dependencies. CUE is a candidate for declarative composition and is adopted only with measurable benefit.
6. **Lifecycle: Docker Compose + Ansible.** Kubernetes is not required.
7. **Providers:** GLPI is the first Service Desk/ITAM; NetBox is network/IPAM/DCIM; MeshCentral for RMM; Zabbix for
   monitoring; Wazuh for security events; Trivy for vulnerabilities and SBOM; Restic/Kopia/PBS for backup; Ansible for
   automation. One owner per data domain; no competing ownership models.
8. **Identity:** OIDC is the standard; Keycloak is the recommended, replaceable IdP; MFA is mandatory before real
   operation; local break-glass remains.
9. **Secrets and PKI:** OpenBao and step-ca are optional modular components, never mandatory for a minimal install.
10. **AI:** LiteLLM is an AI Gateway, not an agent runtime; local, external and hybrid modes are architecturally
    supported; v1 is read-only with budgets, limits, audit and prompt-injection protection.
11. **SIS** is used only with confirmed compatibility, isolation, independent backup and acceptable shared failure
    domain. Logical databases, realms, entities, namespaces and key prefixes are not security boundaries by themselves.
12. **Audit requires an independent protected storage contour**; a hash chain alone is not sufficient.
13. **Security requirements are unchanged.** Six confirmed defects remain OPEN until actually fixed and verified.
14. **Incremental CI (ARCH-19):** Build Once — Test Once — Reuse Verified Results, with deterministic impact analysis
    and machine-readable evidence; skipped checks are never treated as passed.

## Consequences

- Fewer mandatory services and stacks; the minimal profile is core + PostgreSQL (+ optional edge proxy).
- Third-party products keep their own lifecycle and remain functional when UnifiedOps is unavailable.
- Licensing stays compatible with commercial delivery: no source-available/NC components in the distribution,
  copyleft only out-of-process with obligations fulfilled.
- Estimates of effort and TCO are `ESTIMATED` and must be recalculated after E0 measurements.
- The reuse analysis is evidence, not a decision: its open items (O-01…O-08 in the baseline) remain tracked.
- Configuration drift risk grows with the number of components; mitigation is the declarative manifest, the component
  registry and the licence gate.
