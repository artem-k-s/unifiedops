#!/usr/bin/env bash
# Run one E0 check in a cloud runner and record machine-readable evidence.
#
# Contract for check.sh:
#   exit 0  -> EXECUTED_PASS
#   exit 2  -> REQUIRED_PENDING (not implemented / prerequisites missing)
#   other   -> EXECUTED_FAIL
#
# Evidence: e0-evidence/<id>.json (uploaded as an artifact by the workflow).
set -uo pipefail

id="${1:?check id is required}"
dir="scripts/e0/checks/${id}"
meta="${dir}/meta.json"
check="${dir}/check.sh"

if [[ ! -f "${meta}" ]]; then
  echo "unknown check: ${id}" >&2
  exit 2
fi
if [[ ! -x "${check}" ]]; then
  chmod +x "${check}" 2>/dev/null || true
fi

timeout_seconds="${CHECK_TIMEOUT_SECONDS:-900}"
start_epoch=$(date +%s)
started_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
log="$(mktemp)"

set +e
if [[ -x "${check}" ]]; then
  timeout "${timeout_seconds}" bash "${check}" > "${log}" 2>&1
  rc=$?
else
  echo "check.sh is missing or not executable" > "${log}"
  rc=2
fi
set -e

end_epoch=$(date +%s)
duration=$(( end_epoch - start_epoch ))
runner_minutes=$(( (duration + 59) / 60 ))

case "${rc}" in
  0) status="EXECUTED_PASS" ;;
  2) status="REQUIRED_PENDING" ;;
  *) status="EXECUTED_FAIL" ;;
esac

sha="${GITHUB_SHA:-$(git rev-parse HEAD 2>/dev/null || echo unknown)}"
stream=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1],encoding="utf-8"))["stream"])' "${meta}")

mkdir -p e0-evidence
python3 - "${id}" "${stream}" "${status}" "${rc}" "${sha}" "${started_at}" "${duration}" "${runner_minutes}" "${log}" <<'PY'
import json, os, sys, pathlib
check_id, stream, status, rc, sha, started_at, duration, runner_minutes, log_path = sys.argv[1:10]
tail = pathlib.Path(log_path).read_text(encoding="utf-8", errors="replace").splitlines()[-40:]
payload = {
    "schema_version": 1,
    "check": check_id,
    "stream": stream,
    "status": status,
    "exit_code": int(rc),
    "sha": sha,
    "started_at": started_at,
    "duration_seconds": int(duration),
    "runner_minutes": int(runner_minutes),
    "runner": os.environ.get("RUNNER_NAME", ""),
    "os": os.environ.get("RUNNER_OS", ""),
    "log_tail": tail,
}
target = pathlib.Path("e0-evidence") / f"{check_id}.json"
target.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print(f"{check_id}: {status} ({duration}s)")
PY

cat "${log}"
rm -f "${log}"
exit "${rc}"
