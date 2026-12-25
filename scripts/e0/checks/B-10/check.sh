#!/usr/bin/env bash
# B-10 Provider replacement: GLPI -> iTop (limited drill).
#
# Hypothesis (docs/E0_PLAN.md): a second product of the same class switches without
# code changes; contract tests run against both products and the route switches
# without a release. The drill needs the UnifiedOps provider contract, a provider
# registry, two adapter implementations, a route/switch mechanism and contract tests
# executed against both products. This audit verifies whether those exist; it does not
# imitate them.
set -uo pipefail

ID="B-10"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }

rep "# B-10 - provider replacement drill (GLPI -> iTop): prerequisite audit"
rep "checked_at: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
rep "commit: $(git rev-parse HEAD)"

contract_code=$(git grep -lE 'CreateTicket|UpdateTicket|LinkObject|ListTickets' -- '*.go' 2>/dev/null || true)
registry_code=$(git grep -lE 'ProviderRegistry|ProviderRoute|provider_route|provider_ref' -- '*.go' 2>/dev/null || true)
itop_code=$(git grep -lEi 'itop' -- '*.go' '*.py' '*.ts' '*.js' '*.yaml' '*.yml' 2>/dev/null || true)
contract_tests=$(git grep -lE 'CreateTicket|LinkObject|provider' -- '*_test.go' 2>/dev/null || true)

rep ""
rep "## Evidence"
rep "Provider contract implementation in Go: $(printf '%s' "$contract_code" | grep -c . || true)"
[ -n "$contract_code" ] && printf '%s\n' "$contract_code" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Provider registry / route / provider_ref code: $(printf '%s' "$registry_code" | grep -c . || true)"
[ -n "$registry_code" ] && printf '%s\n' "$registry_code" | sed 's/^/  - /' | tee -a "$REPORT"
rep "iTop adapter code/configuration: $(printf '%s' "$itop_code" | grep -c . || true)"
[ -n "$itop_code" ] && printf '%s\n' "$itop_code" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Provider contract tests: $(printf '%s' "$contract_tests" | grep -c . || true)"
[ -n "$contract_tests" ] && printf '%s\n' "$contract_tests" | sed 's/^/  - /' | tee -a "$REPORT"

rep ""
rep "Documented design exists: docs/architecture/PROVIDERS.md (contract CreateTicket/UpdateTicket/LinkObject/ListTickets,"
rep "provider_ref), memory-bank/decisions/ADR-0009-provider-replaceability.md, docs/ARCHITECTURE_BASELINE.md D-08/O-05."

if [ -z "$contract_code" ] || [ -z "$itop_code" ] || [ -z "$registry_code" ]; then
  rep ""
  rep "REQUIRED_PENDING B-10: the drill cannot be executed. The provider contract and the iTop replacement are"
  rep "designed in documentation only; the repository has no Go provider contract implementation, no provider"
  rep "registry/route, no iTop adapter and no contract tests. B-05 proves the GLPI provider-side operations, but a"
  rep "second product cannot be switched in without core code (forbidden to imitate). Unblock: implement the provider"
  rep "contract + registry + two adapters + contract tests, then run the drill against both containers."
  exit 2
fi

rep ""
rep "REQUIRED_PENDING B-10: code prerequisites are present, but the drill orchestration (two stands + route switch"
rep "without a release) is not wired into this check yet."
exit 2
