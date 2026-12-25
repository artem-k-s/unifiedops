#!/usr/bin/env bash
# B-01 - River on PostgreSQL: idempotent enqueue, retries, cancellation, recovery after
# kill -9, organization isolation, concurrency limits.
#
# Status: REQUIRED_PENDING - not implementable in this repository yet, and a simulation
# would be a false positive. Evidence for the decision:
#   * control-plane-go/go.mod has no River dependency (no github.com/riverqueue/...),
#     and no worker/queue process exists in cmd/ or internal/;
#   * jobs/job_executions in go-deployment/configs/init-db.sql are plain tables with no
#     River schema, no river_job, no river_client and no migration that creates them;
#   * there is no cancellation, retry or restart-recovery behaviour to exercise.
# The scenario therefore cannot be executed against the product; it becomes runnable
# after the approved River integration lands (worker mode + river migrations).
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
set -uo pipefail

echo "B-01: REQUIRED_PENDING: River is not implemented in this repository (no river dependency, no worker mode, no river schema);"
echo "B-01: REQUIRED_PENDING: idempotent enqueue, retries, cancellation, kill -9 recovery and per-organization isolation cannot be executed without it."
echo "B-01: REQUIRED_PENDING: re-run this check after the approved River integration (worker process + river migrations) is merged."
exit 2
