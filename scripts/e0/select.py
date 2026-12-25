#!/usr/bin/env python3
"""Select E0 checks for the verification workflow matrix.

Registry: scripts/e0/checks/<id>/{meta.json,check.sh}
Usage: select.py "B-01,B-07" | ""   (empty means all)
Outputs GITHUB_OUTPUT lines: ids=..., matrix=[...]
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

CHECKS_DIR = Path(__file__).resolve().parent / "checks"


def registry() -> dict[str, dict]:
    found: dict[str, dict] = {}
    for meta_path in sorted(CHECKS_DIR.glob("*/meta.json")):
        meta = json.loads(meta_path.read_text(encoding="utf-8"))
        found[meta["id"]] = meta
    return found


def main(argv: list[str]) -> int:
    requested = [item.strip() for item in (argv[1] if len(argv) > 1 else "").split(",") if item.strip()]
    all_checks = registry()
    if requested:
        unknown = [item for item in requested if item not in all_checks]
        if unknown:
            print(f"unknown checks: {', '.join(unknown)}", file=sys.stderr)
            return 2
        selected = requested
    else:
        selected = list(all_checks)
    selected.sort()
    matrix = json.dumps(selected, separators=(",", ":"))
    print(f"ids={','.join(selected)}")
    print(f"matrix={matrix}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
