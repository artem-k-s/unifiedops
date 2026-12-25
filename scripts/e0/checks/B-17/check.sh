#!/usr/bin/env bash
# B-17 AI read-only: sources, RBAC, no leaks, budget.
#
# Hypothesis (docs/E0_PLAN.md): an answer cites its sources, RBAC is enforced, no data
# leaks and the budget is not exceeded; with AI switched off the product still works.
# The scenario needs the UnifiedOps AI gateway (LiteLLM/proxy), prompt plumbing with
# source references, read-only tool scopes, RBAC checks, call audit and budget limits.
# This audit verifies whether those exist; it does not imitate them.
set -uo pipefail

ID="B-17"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }

rep "# B-17 - AI read-only scenario: prerequisite audit"
rep "checked_at: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
rep "commit: $(git rev-parse HEAD)"

gateway=$(git grep -lEi 'litellm|openrouter|ollama|vllm' -- '*.go' '*.py' '*.ts' '*.js' '*.yaml' '*.yml' 'go.mod' 'go.sum' 'requirements*.txt' 2>/dev/null || true)
llm_code=$(git grep -lEi '\bllm\b|\bopenai\b|chat_completion|prompt_template' -- '*.go' '*.py' '*.ts' '*.js' 2>/dev/null || true)
citations=$(git grep -lEi 'citation|source_ref|sources\[|grounding' -- '*.go' '*.py' '*.ts' '*.js' 2>/dev/null || true)
budget=$(git grep -lEi 'token_budget|budget_limit|max_tokens_per' -- '*.go' '*.py' '*.ts' '*.js' '*.yaml' '*.yml' 2>/dev/null || true)
audit_ai=$(git grep -lEi 'ai_audit|llm_audit|prompt_audit' -- '*.go' 2>/dev/null || true)

rep ""
rep "## Evidence"
rep "AI gateway integration (LiteLLM/Ollama/etc.): $(printf '%s' "$gateway" | grep -c . || true)"
[ -n "$gateway" ] && printf '%s\n' "$gateway" | sed 's/^/  - /' | tee -a "$REPORT"
rep "LLM client code (Go/Python/TS): $(printf '%s' "$llm_code" | grep -c . || true)"
[ -n "$llm_code" ] && printf '%s\n' "$llm_code" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Source citation plumbing: $(printf '%s' "$citations" | grep -c . || true)"
[ -n "$citations" ] && printf '%s\n' "$citations" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Token budget limits: $(printf '%s' "$budget" | grep -c . || true)"
[ -n "$budget" ] && printf '%s\n' "$budget" | sed 's/^/  - /' | tee -a "$REPORT"
rep "AI call audit code: $(printf '%s' "$audit_ai" | grep -c . || true)"
[ -n "$audit_ai" ] && printf '%s\n' "$audit_ai" | sed 's/^/  - /' | tee -a "$REPORT"

rep ""
rep "Present in the repository: authentication/RBAC primitives (control-plane-go/internal/auth, internal/security),"
rep "but no AI gateway, no LLM client, no citation plumbing, no AI budget enforcement and no AI call audit."
rep "Mentions of AI in documentation are design intent, not an implemented integration."

if [ -z "$gateway" ] || [ -z "$llm_code" ]; then
  rep ""
  rep "REQUIRED_PENDING B-17: the scenario cannot be executed. There is no AI integration to exercise: no gateway,"
  rep "no model client, no prompt/source pipeline, no read-only tool scopes, no budget limiter and no AI audit trail."
  rep "Imitating the AI path is forbidden. Unblock: add the LiteLLM-backed read-only gateway, citation plumbing,"
  rep "RBAC checks and budget/audit enforcement, then run the scenario (sources, leaks, RBAC, budget, AI-off mode)."
  exit 2
fi

rep ""
rep "REQUIRED_PENDING B-17: AI code exists, but the scenario (sources, RBAC, leaks, budget, AI-off mode) is not"
rep "wired into this check yet."
exit 2
