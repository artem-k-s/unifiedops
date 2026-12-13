---
name: uo-pr-review
description: "Perform an independent read-only review of a UnifiedOps pull request at its exact head."
---
Apply [project rules](../../../AGENTS.md).

Resolve base and head, inspect git diff BASE...HEAD by affected path and compare criteria with tests and CI for that head. Check regressions, conflict status and rollback. Distinguish observed defects from questions.

Use the [independent review template](../../../docs/engineering-foundation/CODEX.md). Lead with blocking findings and state explicitly when none were found.
