# ADR-0002: Safe Infrastructure Execution Model

- Status: Accepted as target; implementation pending
- Date: 2026-11-27

## Context
The current Agent passes command strings to shell interpreters. This is too powerful for customer infrastructure and unsafe as a foundation for AI-assisted operations.

## Decision
- No arbitrary shell as the default public execution contract.
- Use typed, versioned operations with validated arguments.
- Execution providers (including SaltStack) are adapters behind policy enforcement.
- Control Plane performs authentication, authorization, scope checks, policy evaluation and approval.
- Executor revalidates signed job, deadline, target and allowed operation.
- LLM may propose operations but cannot directly execute shell, SQL, Docker socket actions or vault root operations.
- High-impact operations require explicit approval and maintenance window where appropriate.
- Every job has requester, approver, target, policy, correlation ID, deadline, idempotency and result record.
- Verify outcome after execution.

## Consequences
Current arbitrary shell path must be disabled, isolated or replaced before adding more remote operations. Legitimate workflows should migrate to typed action handlers.
