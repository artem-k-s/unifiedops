#!/usr/bin/env bash
# B-02 SDK generation from OpenAPI and the contract operation set.
#
# Hypothesis (docs/E0_PLAN.md): for products with OpenAPI a client is generated and
# covers the contract operation set; generated code replaces hand-written code and
# errors are typed. This audit looks for the executables of that hypothesis in the
# repository: a machine-readable OpenAPI document, a generator configuration, the
# generated client and contract tests. It does not imitate the product.
set -uo pipefail

ID="B-02"
mkdir -p e0-evidence
REPORT="e0-evidence/${ID}-report.md"
: > "$REPORT"
rep() { printf '%s\n' "$*" | tee -a "$REPORT"; }

rep "# B-02 - SDK generation from OpenAPI: prerequisite audit"
rep "checked_at: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
rep "commit: $(git rev-parse HEAD)"

specs=$(git grep -lE '^[[:space:]]*(openapi|swagger)[[:space:]]*:' -- '*.yaml' '*.yml' '*.json' 2>/dev/null || true)
generators=$(git grep -lE 'oapi-codegen|openapi-generator|swagger-codegen|openapitools' -- '*.yml' '*.yaml' '*.json' 'Makefile' '*.mk' '*.sh' 'go.mod' ':(exclude)scripts/e0' 2>/dev/null || true)
generated=$(git ls-files | grep -Ei '(^|/)(sdk|generated|gen)/.*\.(go|ts|js|py)$' || true)
contracts=$(git grep -lE 'CreateTicket|LinkObject|provider_contract|contract test|conformance' -- '*_test.go' 2>/dev/null || true)

spec_count=$(printf '%s' "$specs" | grep -c . || true)
gen_count=$(printf '%s' "$generators" | grep -c . || true)
generated_count=$(printf '%s' "$generated" | grep -c . || true)
contract_count=$(printf '%s' "$contracts" | grep -c . || true)

rep ""
rep "## Evidence"
rep "OpenAPI/Swagger documents: ${spec_count}"
[ -n "$specs" ] && printf '%s\n' "$specs" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Generator configuration/references: ${gen_count}"
[ -n "$generators" ] && printf '%s\n' "$generators" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Generated REST clients: ${generated_count}"
[ -n "$generated" ] && printf '%s\n' "$generated" | sed 's/^/  - /' | tee -a "$REPORT"
rep "Contract/conformance tests: ${contract_count}"
[ -n "$contracts" ] && printf '%s\n' "$contracts" | sed 's/^/  - /' | tee -a "$REPORT"

rep ""
rep "Existing contract assets: docs/api/control-plane-rest-api.md (prose), control-plane-go/api/proto/agent.proto + generate-proto.sh"
rep "(protobuf/gRPC code generation only; it does not generate a REST client from an OpenAPI document)."

if [ "$spec_count" -eq 0 ]; then
  rep ""
  rep "REQUIRED_PENDING B-02: the hypothesis cannot be executed because the repository has no machine-readable"
  rep "OpenAPI document: the REST API is described only in prose (docs/api/control-plane-rest-api.md), there is no"
  rep "OpenAPI generator configuration, no generated REST client and no contract test for the REST operation set."
  rep "The existing protobuf generator (generate-proto.sh) does not satisfy B-02. Unblock: add the OpenAPI document,"
  rep "wire a generator, commit the generated client and the contract test."
  exit 2
fi

if [ "$gen_count" -eq 0 ] || [ "$generated_count" -eq 0 ] || [ "$contract_count" -eq 0 ]; then
  rep ""
  rep "REQUIRED_PENDING B-02: an OpenAPI document exists but the generator, generated client or contract test is missing."
  exit 2
fi

rep ""
rep "REQUIRED_PENDING B-02: prerequisites are present, but running the generator and the contract test is not wired"
rep "into this check yet (the harness runs on the check repository, not on the product pipeline)."
exit 2
