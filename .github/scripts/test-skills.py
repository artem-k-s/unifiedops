"""Fault injection in disposable copies, without editing the checkout."""
import runpy
import tempfile
from pathlib import Path

module = runpy.run_path(str(Path(__file__).with_name("check-skills.py")))
check = module["check"]
with tempfile.TemporaryDirectory() as work:
    root = Path(work).resolve()
    for name in module["NAMES"]:
        d = root / ".agents/skills" / name
        d.mkdir(parents=True)
        path = d / "SKILL.md"
        path.write_text(f'---\nname: {name}\ndescription: "When to run"\n---\n'
                        '[Rules](../../../AGENTS.md)\n\nProcedure\n\nResult\n')
    (root / "AGENTS.md").touch()
    check(root)
    original = path.read_text()
    for old, new in [(name, "wrong-name"), ("When to run", ""), ("---", "--"),
                     ("AGENTS.md", "missing.md"), ("../../../AGENTS.md", "/etc/passwd"),
                     ("\n\nProcedure\n\nResult", "")]:
        path.write_text(original.replace(old, new))
        try:
            check(root)
        except ValueError:
            continue
        raise AssertionError(old)
    path.unlink()
    path.parent.rmdir()
    try:
        check(root)
    except ValueError:
        print("Seven invalid fixtures rejected")
    else:
        raise AssertionError("Missing skill accepted")
