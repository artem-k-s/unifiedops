---
name: uo-session-handoff
description: "Transfer an unfinished UnifiedOps task to another Codex session without losing decisions or retry counts."
---
Apply [project rules](../../../AGENTS.md).

Capture git status -sb, git rev-parse HEAD, outstanding edits and the last verified test results. Include only decisions and links needed to resume. Identify stale evidence if HEAD or base moved.

Fill the [handoff template](../../../docs/engineering-foundation/CODEX.md) with one next action for the same issue.
