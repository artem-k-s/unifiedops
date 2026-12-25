#!/usr/bin/env bash
# B-13 - integration fault tolerance: a provider outage must degrade only its own
# domain, with an explicit error, retries and recovery, never a silent "normal".
#
# Status: REQUIRED_PENDING. The scenario cannot be executed without a provider
# integration to break, and a fake adapter would only test the fake, not the product.
# This check therefore produces a deterministic prerequisite audit instead of a
# simulated PASS.
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
set -uo pipefail

fail() { printf 'B-13: FAIL: %s\n' "$*" >&2; exit 1; }
step() { printf 'B-13: -- %s\n' "$*"; }

[ -d control-plane-go ] || fail "the control plane directory is missing"

count_matches() {
  local pattern=$1
  local count
  count=$(grep -rIl --include='*.go' -E "$pattern" control-plane-go 2>/dev/null | wc -l | tr -d ' ')
  printf '%s' "$count"
}

step "auditing provider integration code (a target for fault injection)"
TICKET_CONTRACT=$(count_matches 'CreateTicket|UpdateTicket|LinkObject|ListTickets')
PROVIDER_REGISTRY=$(count_matches 'provider_registry|ProviderRegistry|providerRef|provider_ref')
PROVIDER_CLIENTS=$(count_matches 'zabbix|glpi|netbox|meshcentral|itop')
CONNECTOR_CONFIGS=$(grep -rIl --include='*.yml' --include='*.yaml' -E 'zabbix|glpi|netbox|meshcentral' . 2>/dev/null | grep -v '^\./docs/' | wc -l | tr -d ' ')

printf 'B-13: provider ticket-contract files: %s\n' "$TICKET_CONTRACT"
printf 'B-13: provider registry/route files: %s\n' "$PROVIDER_REGISTRY"
printf 'B-13: provider client/adapter files: %s\n' "$PROVIDER_CLIENTS"
printf 'B-13: provider connector configs (outside docs): %s\n' "$CONNECTOR_CONFIGS"

if [ "$TICKET_CONTRACT" != 0 ] || [ "$PROVIDER_REGISTRY" != 0 ] || [ "$PROVIDER_CLIENTS" != 0 ] || [ "$CONNECTOR_CONFIGS" != 0 ]; then
  fail "provider integration code now exists, so this audit is stale: replace it with the real outage drill"
fi

step "auditing the documented design (not executable code)"
for doc in docs/architecture/PROVIDERS.md memory-bank/decisions/ADR-0009-provider-replaceability.md; do
  if [ -f "$doc" ]; then
    printf 'B-13: design present: %s\n' "$doc"
  else
    printf 'B-13: design missing: %s\n' "$doc"
  fi
done

step "checking whether any failure path can be injected"
FALLBACK_PATHS=$(count_matches 'fallback|degraded|degradation|circuit.?breaker|retry.?provider')
printf 'B-13: product code files mentioning degradation/retry paths: %s\n' "$FALLBACK_PATHS"

echo "B-13: REQUIRED_PENDING: the repository contains no provider adapter, connector or provider registry, so no provider outage can be injected."
echo "B-13: REQUIRED_PENDING: explicit-error, retry, bounded retry and recovery behaviour of an integration are therefore unprovable; a fake adapter would prove only the fake and is not used."
echo "B-13: REQUIRED_PENDING: unblock with the first real provider adapter (B-03/B-04/B-05/B-06 track) that has failure handling: then degrade that provider (timeout, 5xx, connection refused) and assert an explicit error, bounded retries, recovery and that other domains keep working."
exit 2
