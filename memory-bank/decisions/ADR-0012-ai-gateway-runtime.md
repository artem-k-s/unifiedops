# ADR-0012: AI Gateway and Agent Runtime

- Status: Proposed; v1 scope limited to read-only; requires E0 confirmation
- Date: 2026-12-25

## Context

AI is a mandatory architectural direction but must not be a mandatory dependency. Building models, inference servers
or an agent framework in-house is out of scope. Several source-available AI platforms have licence terms incompatible
with a multi-tenant product.

## Decision

- **LiteLLM is the AI gateway candidate**: model routing, keys, budgets, quotas, request logging.
- **LangGraph is the agent runtime candidate** (from v2). No custom agent framework.
- **MCP** is the tool-integration standard; UnifiedOps implements an MCP client, not a platform of servers.
- Presidio (candidate) plus deterministic filters implement de-identification; it is never treated as an absolute
  confidentiality guarantee.
- Four modes are supported: off, local (Ollama/vLLM), external API, hybrid.
- **v1 scope: read-only** — diagnosis, explanation and recommendations with citations to confirmed data. No actions.
  Actions require RBAC, approval, MFA and are introduced in v2+.
- Data policy: infrastructure data is untrusted input; secrets are never sent; deterministic classification decides
  whether an external call is allowed; uncertainty blocks the call.

## Consequences

- Dify is excluded (multi-tenant use requires a commercial licence); n8n is excluded from delivery (Sustainable Use
  Licence); Open WebUI is optional only with its branding preserved.
- Every AI call is audited (model, volume, policy decision); cross-tenant context leakage is prevented by scoping in
  the gateway, not by prompt instructions.
- Without AI the product remains fully functional.
