#!/usr/bin/env python3
"""Verified Evidence records for ARCH-19.

One evidence file per CI level. The record is machine-readable and is validated
by an independent job before the Quality Gate may pass.

Rules (see docs/ARCHITECTURE_BASELINE.md §7 and docs/development/CI_IMPLEMENTATION.md):

* a skipped check is never a pass;
* ``REUSED_VERIFIED`` is accepted only with a source SHA, a source run and a
  proof that all significant inputs match (fingerprint + combined tree);
* ``NOT_APPLICABLE`` is accepted only with a written justification;
* ``EXECUTED_FAIL``, ``REQUIRED_PENDING``, ``INVALIDATED`` always fail the gate.

Usage:
    evidence.py write --dir evidence --level code --status EXECUTED_PASS \
        --sha <sha> --fingerprint <fp> --combined-tree <tree> [--artifact-digest sha256:...]
    evidence.py validate --dir evidence --require docs,code --expected-sha <sha> \
        [--expected-fingerprint <fp>] [--expected-combined-tree <tree>]
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sys
from datetime import datetime, timezone
from pathlib import Path

SCHEMA_VERSION = 1
LEVELS = ("docs", "ci", "code", "security", "deployment", "release")
STATUSES = (
    "EXECUTED_PASS",
    "EXECUTED_FAIL",
    "REUSED_VERIFIED",
    "NOT_APPLICABLE",
    "REQUIRED_PENDING",
    "INVALIDATED",
)
PASSING = {"EXECUTED_PASS", "REUSED_VERIFIED", "NOT_APPLICABLE"}
REQUIRED_KEYS = (
    "level",
    "status",
    "sha",
    "fingerprint",
    "combined_tree",
    "recorded_at",
    "schema_version",
)


def _now() -> str:
    return datetime.now(timezone.utc).replace(microsecond=0).isoformat().replace("+00:00", "Z")


def build_record(
    level: str,
    status: str,
    sha: str,
    fingerprint: str,
    combined_tree: str,
    artifact_digest: str = "",
    suite: str = "",
    toolchain: str = "",
    os_arch: str = "",
    runner: str = "",
    note: str = "",
    justification: str = "",
    source_sha: str = "",
    source_run: str = "",
    inputs_match: bool = False,
) -> dict:
    if level not in LEVELS:
        raise SystemExit(f"unknown level: {level}")
    if status not in STATUSES:
        raise SystemExit(f"unknown status: {status}")
    return {
        "schema_version": SCHEMA_VERSION,
        "level": level,
        "status": status,
        "sha": sha,
        "fingerprint": fingerprint,
        "combined_tree": combined_tree,
        "artifact_digest": artifact_digest,
        "suite": suite,
        "toolchain": toolchain,
        "os_arch": os_arch,
        "runner": runner,
        "note": note,
        "justification": justification,
        "reused_from": {"sha": source_sha, "run": source_run, "inputs_match": inputs_match},
        "recorded_at": _now(),
    }


def validate_record(
    record: dict,
    expected_sha: str,
    fingerprint: str,
    tree: str,
    required_level: str | None = None,
    require_fingerprint: bool = False,
    require_tree: bool = False,
) -> list[str]:
    problems: list[str] = []
    for key in REQUIRED_KEYS:
        if key not in record:
            problems.append(f"missing key: {key}")
    if problems:
        return problems

    if record.get("schema_version") != SCHEMA_VERSION:
        problems.append(f"unsupported schema_version: {record.get('schema_version')}")
    if required_level and record.get("level") != required_level:
        problems.append(f"level mismatch: {record.get('level')} != {required_level}")
    if require_fingerprint and not str(record.get("fingerprint", "")).strip():
        problems.append("fingerprint is required but empty")
    if require_tree and not str(record.get("combined_tree", "")).strip():
        problems.append("combined tree is required but empty")

    status = record["status"]
    if status not in STATUSES:
        problems.append(f"unknown status: {status}")
        return problems
    if status not in PASSING:
        problems.append(f"status {status} is not acceptable for the gate")
    if status == "NOT_APPLICABLE" and not str(record.get("justification", "")).strip():
        problems.append("NOT_APPLICABLE requires a justification")
    if status == "REUSED_VERIFIED":
        reused = record.get("reused_from") or {}
        if not reused.get("sha") or not reused.get("run"):
            problems.append("REUSED_VERIFIED requires source sha and run id")
        if not reused.get("inputs_match"):
            problems.append("REUSED_VERIFIED requires proven input match")
        if record.get("sha") == reused.get("sha"):
            problems.append("REUSED_VERIFIED must keep the original source sha")

    if expected_sha and record.get("sha") != expected_sha:
        problems.append(f"sha mismatch: {record.get('sha')} != {expected_sha}")
    if fingerprint and record.get("fingerprint") != fingerprint:
        problems.append("fingerprint mismatch")
    if tree and record.get("combined_tree") != tree:
        problems.append("combined tree mismatch")
    return problems


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verified Evidence for ARCH-19")
    sub = parser.add_subparsers(dest="command", required=True)

    write = sub.add_parser("write", help="write one evidence record")
    write.add_argument("--dir", required=True)
    write.add_argument("--level", required=True)
    write.add_argument("--status", required=True)
    write.add_argument("--sha", required=True)
    write.add_argument("--fingerprint", default="")
    write.add_argument("--combined-tree", default="")
    write.add_argument("--artifact-digest", default="")
    write.add_argument("--suite", default="")
    write.add_argument("--toolchain", default="")
    write.add_argument("--os-arch", default="")
    write.add_argument("--runner", default="")
    write.add_argument("--note", default="")
    write.add_argument("--justification", default="")
    write.add_argument("--source-sha", default="")
    write.add_argument("--source-run", default="")
    write.add_argument("--inputs-match", action="store_true")

    check = sub.add_parser("validate", help="validate evidence for required levels")
    check.add_argument("--dir", required=True)
    check.add_argument("--require", required=True, help="comma separated levels")
    check.add_argument("--expected-sha", default="")
    check.add_argument("--expected-fingerprint", default="")
    check.add_argument("--expected-combined-tree", default="")
    check.add_argument("--require-fingerprint", action="store_true")
    check.add_argument("--require-combined-tree", action="store_true")
    check.add_argument("--out")

    args = parser.parse_args(argv)

    if args.command == "write":
        record = build_record(
            level=args.level,
            status=args.status,
            sha=args.sha,
            fingerprint=args.fingerprint,
            combined_tree=args.combined_tree,
            artifact_digest=args.artifact_digest,
            suite=args.suite,
            toolchain=args.toolchain,
            os_arch=args.os_arch,
            runner=args.runner,
            note=args.note,
            justification=args.justification,
            source_sha=args.source_sha,
            source_run=args.source_run,
            inputs_match=args.inputs_match,
        )
        directory = Path(args.dir)
        directory.mkdir(parents=True, exist_ok=True)
        target = directory / f"{args.level}.json"
        target.write_text(
            json.dumps(record, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
            encoding="utf-8",
        )
        digest = hashlib.sha256(target.read_bytes()).hexdigest()
        print(f"evidence written: {target} sha256:{digest}")
        return 0

    directory = Path(args.dir)
    required = [item.strip() for item in args.require.split(",") if item.strip()]
    if not required:
        # Fail closed: an empty requirement set must never produce a green gate.
        print("validate: --require is empty; refusing to report success", file=sys.stderr)
        return 2
    summary: dict = {
        "schema_version": SCHEMA_VERSION,
        "required": required,
        "levels": {},
        "ok": True,
        "problems": [],
    }
    for level in required:
        path = directory / f"{level}.json"
        if not path.exists():
            summary["levels"][level] = "REQUIRED_PENDING"
            summary["ok"] = False
            summary["problems"].append(f"{level}: evidence missing (REQUIRED_PENDING)")
            continue
        record = json.loads(path.read_text(encoding="utf-8"))
        problems = validate_record(
            record,
            args.expected_sha,
            args.expected_fingerprint,
            args.expected_combined_tree,
            required_level=level,
            require_fingerprint=args.require_fingerprint,
            require_tree=args.require_combined_tree,
        )
        summary["levels"][level] = record.get("status", "INVALIDATED")
        if problems:
            summary["ok"] = False
            summary["problems"].extend(f"{level}: {problem}" for problem in problems)

    payload = json.dumps(summary, ensure_ascii=False, indent=2, sort_keys=True)
    if args.out:
        Path(args.out).write_text(payload + "\n", encoding="utf-8")
    print(payload)
    return 0 if summary["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
