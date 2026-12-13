---
name: uo-docs-sync
description: "Reconcile UnifiedOps documentation and task status with the tested diff and owner decisions."
---
Apply [project rules](../../../AGENTS.md).

Compare the task card, diff, test evidence and acceptance record against the documentation criteria. Edit only affected sections. Link canonical procedures and check changed links with python3 .github/scripts/check-changed-doc-links.py origin/main after commit.

Return updated paths, justified omissions and the evidence supporting each status change.
