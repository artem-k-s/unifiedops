#!/usr/bin/env python3
"""Lightweight documentation checks used by the documentation-only CI level.

ARCH-19 keeps the documentation path cheap (target: under two minutes, no Go
toolchain, no Docker build, no database). Checks are offline and dependency-free.

Enforcement is scoped to what actually changed, so pre-existing documents do not
fail a documentation-only PR:

* relative links are validated only in added lines;
* secrets are detected in added lines (a real secret scan runs as a separate
  `trivy fs --scanners secret` step in the workflow);
* Markdown structure (balanced fences, heading jumps, trailing newline) is
  validated only for newly added documents;
* required metadata header is enforced only for newly added canonical documents.

Usage:
    docs_checks.py --base <sha> --head <sha> [--repo .] [--out report.json]
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
from pathlib import Path
from urllib.parse import unquote, urlsplit

LINK = re.compile(r"\]\(<?([^)\s>]+)>?(?:\s+\"[^\"]*\")?\)")
HEADING = re.compile(r"^(#{1,6})\s")
SECRET_PATTERNS = [
    re.compile(r"gh[pousr]_[A-Za-z0-9]{20,}"),
    re.compile(r"github_pat_[A-Za-z0-9_]{20,}"),
    re.compile(r"AKIA[0-9A-Z]{16}"),
    re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----"),
    re.compile(r"(?i)\b(password|passwd|secret|token)\s*[:=]\s*[\"'][^\"'\s]{12,}[\"']"),
]
REQUIRED_HEADER = ("status:", "applies_to:", "last_verified:")
# Documentation-level files without Markdown structure: verified by the secret scan.
NON_MARKDOWN_DOCS = {"LICENSE", "NOTICE", ".clinerules"}
# Historical documents are exempt from the metadata header requirement.
HEADER_EXEMPT = {
    "docs/FEATURES.md",
    "docs/ROADMAP.md",
    "docs/PROJECT_AUDIT_2026-11-27.md",
    "docs/PHASE0_CHECKPOINT1.md",
    "docs/PHASE0_CHECKPOINT2.md",
    "docs/PHASE0_COMPLETE.md",
    "docs/PHASE0_SUMMARY.md",
    "docs/PHASE0_TESTING_SESSION.md",
    "docs/architecture/02-components.md",
    "SECURITY_AUDIT.md",
}


def git(repo: Path, *args: str) -> str:
    return subprocess.check_output(
        ["git", "-C", str(repo), *args], text=True, encoding="utf-8"
    ).strip()


def changed_documents(repo: Path, base: str, head: str) -> list[dict]:
    """Changed documentation files with their git status letter."""
    raw = git(repo, "diff", "--name-status", "--no-renames", base, head)
    documents: list[dict] = []
    for line in raw.splitlines():
        if not line.strip():
            continue
        status, path = line.split("\t", 1)
        if not path.endswith(".md"):
            continue
        documents.append({"status": status[:1], "path": path})
    documents.sort(key=lambda item: item["path"])
    return documents


def added_lines(repo: Path, base: str, head: str, path: str) -> list[str]:
    """Lines added by the change (unified=0), without diff headers."""
    raw = git(repo, "diff", "--no-ext-diff", "--unified=0", base, head, "--", path)
    lines: list[str] = []
    for line in raw.splitlines():
        if line.startswith("+") and not line.startswith("+++"):
            lines.append(line[1:])
    return lines


def check_links(lines: list[str], document: Path) -> list[str]:
    problems: list[str] = []
    for line in lines:
        for match in LINK.finditer(line):
            target = match.group(1)
            parts = urlsplit(target)
            if parts.scheme or parts.netloc or not parts.path or parts.path.startswith("/"):
                continue
            candidate = (document.parent / unquote(parts.path)).resolve()
            if not candidate.exists():
                problems.append(f"missing link target: {target}")
    return problems


def check_secrets(lines: list[str]) -> list[str]:
    problems: list[str] = []
    for line in lines:
        for pattern in SECRET_PATTERNS:
            for match in pattern.finditer(line):
                problems.append(f"possible secret: {match.group(0)[:24]}...")
    return problems


def check_markdown(document: Path) -> list[str]:
    """Structural checks for newly added documents only."""
    problems: list[str] = []
    raw = document.read_bytes()
    lines = raw.decode("utf-8").splitlines()
    fences = sum(1 for line in lines if line.strip().startswith("```"))
    if fences % 2 != 0:
        problems.append("unbalanced code fence")
    previous_level = 0
    for number, line in enumerate(lines, start=1):
        if "\t" in line:
            problems.append(f"tab character at line {number}")
            break
        heading = HEADING.match(line)
        if heading:
            level = len(heading.group(1))
            if previous_level and level > previous_level + 1:
                problems.append(f"heading level jump at line {number}: h{previous_level} -> h{level}")
            previous_level = level
    if raw and not raw.endswith(b"\n"):
        problems.append("missing trailing newline")
    return problems


def check_header(document: Path, repo: Path) -> list[str]:
    relative = document.resolve().relative_to(repo.resolve()).as_posix()
    if relative in HEADER_EXEMPT:
        return []
    if not relative.startswith("docs/"):
        return []
    head = document.read_text(encoding="utf-8")[:1200]
    missing = [field for field in REQUIRED_HEADER if field not in head]
    if missing:
        return [f"missing metadata: {', '.join(missing)}"]
    return []


def non_markdown_documents(repo: Path, base: str, head: str) -> list[str]:
    raw = git(repo, "diff", "--name-status", "--no-renames", base, head)
    paths: list[str] = []
    for line in raw.splitlines():
        if not line.strip():
            continue
        _, path = line.split("\t", 1)
        if path.endswith(".md"):
            continue
        if path in NON_MARKDOWN_DOCS or (path.startswith("docs/") and path.endswith(".csv")):
            paths.append(path)
    return sorted(paths)


def run(repo: Path, base: str, head: str) -> dict:
    documents = changed_documents(repo, base, head)
    other_docs = non_markdown_documents(repo, base, head)
    result: dict = {"schema_version": 1, "documents": [], "ok": True, "checked": 0}
    for entry in documents:
        document = repo / entry["path"]
        payload = {
            "path": entry["path"],
            "status": entry["status"],
            "problems": [],
            "scope": "added lines" if entry["status"] != "A" else "added lines + document structure",
        }
        if document.exists():
            lines = added_lines(repo, base, head, entry["path"])
            payload["problems"].extend(check_links(lines, document))
            payload["problems"].extend(check_secrets(lines))
            if entry["status"] == "A":
                payload["problems"].extend(check_markdown(document))
                payload["problems"].extend(check_header(document, repo))
            result["checked"] += 1
        if payload["problems"]:
            result["ok"] = False
        result["documents"].append(payload)
    result["non_markdown"] = other_docs
    if result["checked"] == 0 and not other_docs:
        # A documentation level that verified nothing must not report success.
        result["ok"] = False
        result["problems"] = ["no documentation files were checked"]
    elif result["checked"] == 0:
        result["note"] = (
            "no Markdown documents changed; non-Markdown documentation is covered by the secret scan: "
            + ", ".join(other_docs)
        )
    return result


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Documentation-only CI checks")
    parser.add_argument("--base", required=True)
    parser.add_argument("--head", default="HEAD")
    parser.add_argument("--repo", default=".")
    parser.add_argument("--out")
    args = parser.parse_args(argv)

    repo = Path(args.repo).resolve()
    result = run(repo, args.base, args.head)
    if result["checked"] == 0:
        # A documentation level that verified nothing must not report success.
        result["ok"] = False
        result["problems"] = ["no documentation files were checked"]
    payload = json.dumps(result, ensure_ascii=False, indent=2)
    if args.out:
        Path(args.out).write_text(payload + "\n", encoding="utf-8")
    for document in result["documents"]:
        for problem in document["problems"]:
            print(f"{document['path']}: {problem}", file=sys.stderr)
    print(
        f"checked {result['checked']} document(s): {'ok' if result['ok'] else 'failed'}"
    )
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
