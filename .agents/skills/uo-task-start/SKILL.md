---
name: uo-task-start
description: "Start one approved UnifiedOps issue or check readiness before editing."
---
Apply [project rules](../../../AGENTS.md).

Read the issue criteria and dependency rows. Check git status -sb, git worktree list and the fetched base SHA. Verify prerequisite merges and CI. Compare proposed paths with open PRs and active worktrees.

Return a task card with issue, status, base, branch, paths, acceptance tests and blockers. Use the [worktree example](../../../docs/engineering-foundation/CODEX.md) for concurrent work.
