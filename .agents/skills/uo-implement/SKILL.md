---
name: uo-implement
description: "Implement a bounded change for a ready UnifiedOps task with an agreed task card."
---
Apply [project rules](../../../AGENTS.md).

Map each criterion to the smallest owning function and nearest test. Reproduce the gap, add a failing regression where possible, then change the owning code. Inspect git diff --stat and the targeted diff including new files.

Return criterion → changed paths → test. Flag new interfaces or overlapping edits before expanding scope.
