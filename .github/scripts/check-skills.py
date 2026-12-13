"""Lint the repository's deliberately small Codex SKILL.md subset."""
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
NAMES = {"uo-" + s for s in ("task-start", "implement", "test", "security-review",
                             "docs-sync", "pr-review", "release", "session-handoff")}


def check(root):
    folder = root / ".agents/skills"
    if folder.resolve() != folder or {p.name for p in folder.iterdir()} != NAMES:
        raise ValueError("Unexpected skills directory or inventory")
    for name in sorted(NAMES):
        path = folder / name / "SKILL.md"
        if path.resolve() != path or not path.is_file():
            raise ValueError(f"{name}: require a regular SKILL.md")
        lines = path.read_text(encoding="utf-8").splitlines()
        if (len(lines) < 6 or lines[:2] != ["---", f"name: {name}"] or lines[3] != "---"
                or not lines[2].startswith('description: "')):
            raise ValueError(f"{name}: expected name and quoted description")
        description = json.loads(lines[2].removeprefix("description: "))
        if not description.strip() or len(description) > 1024 or not description.isprintable():
            raise ValueError(f"{name}: invalid description")
        body = "\n".join(lines[4:])
        links = re.findall(r"\[[^\]\n]+\]\(([^)\n]+)\)", body)
        if ("../../../AGENTS.md" not in links or body.count("](") != len(links)
                or len(body.split("\n\n")) < 3 or not body.strip().split("\n\n")[-1].strip()):
            raise ValueError(f"{name}: expected rules link, procedure and result")
        for link in links:
            target = (path.parent / link).resolve()
            if Path(link).is_absolute() or not target.is_relative_to(root) or not target.is_file():
                raise ValueError(f"{name}: invalid repository link {link}")


if __name__ == "__main__":
    check(ROOT)
    print("Validated eight Codex skills and local links")
