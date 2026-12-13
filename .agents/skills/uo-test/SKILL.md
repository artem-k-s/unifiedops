---
name: uo-test
description: "Choose and run targeted UnifiedOps regressions and applicable CI checks after a change."
---
Apply [project rules](../../../AGENTS.md).

Map changed packages to focused go -C MODULE test -run PATTERN ./path tests. Select applicable targets from the [Makefile](../../../Makefile), including test-tls for transport, test-all for database changes or check-skills for workflow edits. Match CI services and record the tested commit.

Report commands, environment, outcomes, CI URL and uncovered cases. For failures group attempts by root cause and record the count.
