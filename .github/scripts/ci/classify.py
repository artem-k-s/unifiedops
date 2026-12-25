#!/usr/bin/env python3
"""Deterministic change classifier for ARCH-19.

The classifier answers one question: which CI levels must run for a given set of
changes? It is intentionally simple, data-driven and testable offline. It never
looks at commit messages, authors or AI suggestions.

Usage:
    classify.py --base <sha> --head <sha> [--repo .] [--out file.json]
    classify.py --files-file changes.txt [--out file.json]

Output JSON (schema_version 1) contains:
    files        list of {status, path, blob}
    areas        list of matched areas (sorted)
    flags        docs_only / needs_code / needs_security /
                 needs_deployment / needs_release / needs_ci
    levels       ordered list of CI levels to execute
    fingerprint  stable digest of (status, path, blob) for evidence reuse
    reasons      human-readable explanation lines
"""

from __future__ import annotations

import argparse
import fnmatch
import hashlib
import json
import os
import subprocess
import sys
from pathlib import Path

SCHEMA_VERSION = 1
RULES_PATH = Path(__file__).resolve().parents[2] / "ci" / "classification-rules.json"

# Ordered levels: the order defines execution/reporting order, not importance.
LEVEL_ORDER = [
    "docs",
    "ci",
    "code",
    "security",
    "deployment",
    "release",
]


def _match(path: str, patterns: list[str]) -> bool:
    for pattern in patterns:
        if pattern.endswith("/**"):
            prefix = pattern[:-3]
            if path == prefix or path.startswith(prefix + "/"):
                return True
        elif pattern.startswith("**/"):
            if path.endswith(pattern[2:]) or fnmatch.fnmatch(path, pattern):
                return True
        elif fnmatch.fnmatch(path, pattern):
            return True
    return False


def load_rules(path: Path = RULES_PATH) -> dict:
    with path.open("r", encoding="utf-8") as handle:
        rules = json.load(handle)
    if rules.get("schema_version") != SCHEMA_VERSION:
        raise SystemExit(f"unsupported rules schema: {rules.get('schema_version')}")
    return rules


def classify_paths(files: list[dict], rules: dict) -> dict:
    """Classify an explicit list of changed files.

    ``files`` items: {"status": "A|M|D|R", "path": str, "blob": str}
    """
    # Sorting makes the fingerprint independent of git output order.
    files = sorted(files, key=lambda item: item["path"])
    areas: list[str] = []
    reasons: list[str] = []
    unknown: list[str] = []

    for item in files:
        path = item["path"]
        matched = None
        for rule in rules["rules"]:
            if _match(path, rule["patterns"]):
                matched = rule["area"]
                reasons.append(f"{path} -> {matched}")
                break
        if matched is None:
            unknown.append(path)
            reasons.append(f"{path} -> unknown (fallback: run all checks)")
        if matched and matched not in areas:
            areas.append(matched)
        if "unknown" not in areas and matched is None:
            areas.append("unknown")

    areas = sorted(set(areas))
    forbidden = set(rules.get("forbidden_docs_only_areas", []))
    docs_only = bool(files) and "docs" in areas and not (set(areas) & forbidden)

    levels: list[str] = []
    if not files:
        # An empty change set must never be treated as "nothing to check".
        areas = ["unknown"]
        reasons.append("empty change set -> unknown (fallback: run all checks)")
    if docs_only:
        levels = ["docs"]
    else:
        for area in areas:
            for rule in rules["rules"]:
                if rule["area"] == area:
                    for level in rule["levels"]:
                        if level not in levels:
                            levels.append(level)
        if "unknown" in areas:
            levels = list(LEVEL_ORDER)
        levels = [lvl for lvl in LEVEL_ORDER if lvl in levels]

    flags = {
        "docs_only": docs_only,
        "needs_docs": "docs" in levels,
        "needs_ci": "ci" in levels,
        "needs_code": "code" in levels,
        "needs_security": "security" in levels,
        "needs_deployment": "deployment" in levels,
        "needs_release": "release" in levels,
    }

    fingerprint_source = "\n".join(
        f"{item['status']}\t{item['path']}\t{item['blob']}" for item in files
    )
    fingerprint = hashlib.sha256(fingerprint_source.encode("utf-8")).hexdigest()

    return {
        "schema_version": SCHEMA_VERSION,
        "files": files,
        "areas": areas,
        "flags": flags,
        "levels": levels,
        "fingerprint": fingerprint,
        "reasons": reasons,
    }


def _git(repo: Path, *args: str) -> str:
    return subprocess.check_output(
        ["git", "-C", str(repo), *args], text=True, encoding="utf-8"
    ).strip()


def _git_quiet(repo: Path, *args: str) -> str | None:
    """Run git without leaking expected-failure diagnostics to the CI log."""
    try:
        return subprocess.check_output(
            ["git", "-C", str(repo), *args],
            text=True,
            encoding="utf-8",
            stderr=subprocess.DEVNULL,
        ).strip()
    except subprocess.CalledProcessError:
        return None


def changed_files_from_git(repo: Path, base: str, head: str) -> tuple[list[dict], str, str]:
    """Return (files, merge_base, combined_tree_sha).

    ``combined_tree_sha`` is the tree produced by merging base and head; it is the
    combined-tree validation input for evidence (ARCH-19).
    """
    # Manually dispatched runs pass the empty tree object as the base.
    merge_base = _git_quiet(repo, "merge-base", base, head) or base
    raw = _git(repo, "diff", "--name-status", "--no-renames", merge_base, head)
    files: list[dict] = []
    for line in raw.splitlines():
        if not line.strip():
            continue
        parts = line.split("\t")
        status = parts[0][:1]
        path = parts[-1]
        try:
            blob = _git(repo, "rev-parse", f"{head}:{path}")
        except subprocess.CalledProcessError:
            # Deleted files have no blob in head.
            try:
                blob = _git(repo, "rev-parse", f"{merge_base}:{path}")
            except subprocess.CalledProcessError:
                blob = "0" * 40
        files.append({"status": status, "path": path, "blob": blob})
    files.sort(key=lambda item: item["path"])
    combined_tree = combined_tree_sha(repo, base, head)
    return files, merge_base, combined_tree


def combined_tree_sha(repo: Path, base: str, head: str) -> str:
    """Tree SHA of the merged result (git merge-tree --write-tree)."""
    out = _git_quiet(repo, "merge-tree", "--write-tree", base, head)
    if not out:
        return ""
    return out.splitlines()[0].strip()


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Classify changes for ARCH-19")
    parser.add_argument("--base")
    parser.add_argument("--head", default="HEAD")
    parser.add_argument("--repo", default=".")
    parser.add_argument("--files-file", help="newline separated paths (offline mode)")
    parser.add_argument("--out", help="write JSON to this path")
    args = parser.parse_args(argv)

    repo = Path(args.repo).resolve()
    rules = load_rules()

    if args.files_file:
        paths = [
            line.strip().lstrip("\ufeff")
            for line in Path(args.files_file).read_text(encoding="utf-8-sig").splitlines()
            if line.strip()
        ]
        files = [{"status": "M", "path": p, "blob": "0" * 40} for p in paths]
        result = classify_paths(files, rules)
        result.update({"base": None, "head": None, "merge_base": None, "combined_tree": ""})
    else:
        if not args.base:
            parser.error("--base is required outside --files-file mode")
        files, merge_base, combined_tree = changed_files_from_git(repo, args.base, args.head)
        result = classify_paths(files, rules)
        result.update(
            {
                "base": args.base,
                "head": _git(repo, "rev-parse", args.head),
                "merge_base": merge_base,
                "combined_tree": combined_tree,
            }
        )

    try:  # keep UTF-8 output on consoles with a legacy codepage
        sys.stdout.reconfigure(encoding="utf-8")
    except Exception:
        pass
    payload = json.dumps(result, ensure_ascii=False, indent=2, sort_keys=True)
    if args.out:
        Path(args.out).write_text(payload + "\n", encoding="utf-8")
    print(payload)
    return 0


if __name__ == "__main__":
    sys.exit(main())
