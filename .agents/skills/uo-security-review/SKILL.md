---
name: uo-security-review
description: "Review UnifiedOps changes affecting trust boundaries, tenant access, secrets or privileged operations."
---
Apply [project rules](../../../AGENTS.md).

Trace changed input through identity, tenant lookup, authorization, action and audit. For CI changes trace trigger, runner, permissions and artifacts instead. Check wrong-tenant, denied-role or tampered-input regressions as applicable in isolation.

Return boundary, file and line, impact, evidence, missing negative tests and residual risk. Identify any proposed trust change for owner review.
