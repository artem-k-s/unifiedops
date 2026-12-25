#!/usr/bin/env bash
# B-11 Provider instance switch: no duplicate assets, routing by scope.
#
# Hypothesis (docs/E0_PLAN.md): a second instance of the same product is used without
# duplicating assets; reconciliation by natural key keeps one record, and the switch is
# auditable. The drill needs the UnifiedOps asset registry with provider_ref, natural
# key reconciliation, per-instance routing and audit. This audit verifies whether those
# exist; it does not imitate them.
set -uo pipefail

ID="B-11"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }

rep "# B-11 - provider instance switch / asset reconciliation: prerequisite audit"
rep "checked_at: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
rep "commit: $(git rev-parse HEAD)"

instance=$(git grep -lEi 'provider_instance|providerinstance' -- '*.go' 2>/dev/null || true)
refs=$(git grep -lE 'provider_ref|ProviderRef' -- '*.go' 'migrations/*.sql' 2>/dev/null || true)
natural=$(git grep -lEi 'natural_key|naturalkey|reconcil' -- '*.go' 2>/dev/null || true)
routing=$(git grep -lEi 'provider_route|route_by|scope_route' -- '*.go' 2>/dev/null || true)
tests=$(git grep -lEi 'reconcil|provider_instance|no duplicate' -- '*_test.go' 2>/dev/null || true)

rep ""
rep "## Evidence"
rep "Provider instance code: $(printf '%s' "$instance" | grep -c . || true)"
[ -n "$instance" ] && printf '%s\n' "$instance" | sed 's/^/  - /' | tee -a "$REPORT"
rep "provider_ref code/migrations: $(printf '%s' "$refs" | grep -c . || true)"
[ -n "$refs" ] && printf '%s\n' "$refs" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Natural-key reconciliation code: $(printf '%s' "$natural" | grep -c . || true)"
[ -n "$natural" ] && printf '%s\n' "$natural" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Per-instance routing code: $(printf '%s' "$routing" | grep -c . || true)"
[ -n "$routing" ] && printf '%s\n' "$routing" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Reconciliation/duplicate tests: $(printf '%s' "$tests" | grep -c . || true)"
[ -n "$tests" ] && printf '%s\n' "$tests" | sed 's/^/  - /' | tee -a "$REPORT"

rep ""
rep "Documented design exists: docs/architecture/PROVIDERS.md, docs/ARCHITECTURE_BASELINE.md (provider_ref,"
rep "canonical identifiers), memory-bank/decisions/ADR-0010-asset-registry.md."

if [ -z "$refs" ] || [ -z "$natural" ]; then
  rep ""
  rep "REQUIRED_PENDING B-11: the drill cannot be executed. The repository has no asset registry with provider_ref,"
  rep "no natural-key reconciliation and no per-instance routing in code; these are designed in documentation only."
  rep "Without the UnifiedOps core a second provider instance cannot be attached or reconciled (imitation is"
  rep "forbidden). Unblock: implement provider_ref + registry + reconciliation + audit, then run the two-instance drill."
  exit 2
fi

rep ""
rep "REQUIRED_PENDING B-11: code prerequisites are present, but the two-instance drill is not wired into this check yet."
exit 2
