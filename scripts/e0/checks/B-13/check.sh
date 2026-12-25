#!/usr/bin/env bash
# B-13 - integration fault tolerance: a provider outage degrades only its own domain,
# with an explicit error, retries and recovery, never a silent "normal" state.
#
# Status: REQUIRED_PENDING - the product currently has no provider integrations to
# degrade, so the scenario cannot be executed and a mock would be a false positive.
# Evidence for the decision:
#   * the repository contains no provider adapter or connector implementation (no
#     Zabbix/GLPI/NetBox/MeshCentral clients, no provider registry runtime);
#   * the control plane stores inventory reported by its own agent, so there is no
#     external provider call path whose outage could be injected;
#   * without an integration there is no "silent normal" risk to prove absent.
# The scenario becomes runnable once at least one provider adapter and its failure
# handling (explicit error, retry, recovery) exist.
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
set -uo pipefail

echo "B-13: REQUIRED_PENDING: no provider integrations exist in this repository, so provider-outage degradation cannot be executed."
echo "B-13: REQUIRED_PENDING: explicit-error, retry and recovery behaviour of an integration is unproven until a provider adapter lands."
echo "B-13: REQUIRED_PENDING: re-run this check together with the first provider adapter (B-03/B-04/B-05/B-06 track)."
exit 2
