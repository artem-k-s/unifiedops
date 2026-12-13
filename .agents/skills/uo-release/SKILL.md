---
name: uo-release
description: "Prepare or assess an unsigned UnifiedOps release candidate and its verification evidence."
---
Apply [project rules](../../../AGENTS.md).

Match VERSION, reviewed SHA and green CI. Follow the [release procedure](../../../docs/releases/README.md) for make release-candidate, make release-test, independent comparison, checksum and scan coverage. Check compatibility, recovery evidence and native platform gates.

Return candidate identity, evidence paths, unsupported platforms and outstanding approvals. End at the unsigned candidate.
