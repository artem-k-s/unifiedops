"""Release state transitions and filesystem trust boundary."""
import os
import sqlite3
import tempfile
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

from verify import authorize, finish, journal


def reject(fn, *args):
    try:
        fn(*args)
    except (SystemExit, OSError):
        return
    raise AssertionError(args)


with tempfile.TemporaryDirectory() as temp:
    root = Path(temp)
    state = root / "history.db"

    def reserve(version, ticket=None, sha="a"):
        return authorize(SimpleNamespace(state=state, target="linux-amd64", version=version,
                                         commit=sha, rollback=ticket, bootstrap=not state.exists()))

    first = reserve("1.0.0-rc.2")
    reject(reserve, "1.0.0")
    reject(finish, state, first, "1.0.0-rc.2", "b", "installed")
    finish(state, first, "1.0.0-rc.2", "a", "installed")
    reject(finish, state, first, "1.0.0-rc.2", "a", "failed")
    finish(state, reserve("1.0.0-rc.10"), "1.0.0-rc.10", "a", "failed")
    reject(reserve, "1.0.0-rc.10")
    finish(state, reserve("1.0.0"), "1.0.0", "a", "installed")
    reject(reserve, "1.0.0+other")
    reject(reserve, "1.0.0-rc.10", "OPS-1")
    reject(reserve, "1.0.0-rc.2", "OPS-1", "b")
    finish(state, reserve("1.0.0-rc.2", "OPS-1"), "1.0.0-rc.2", "a", "installed")
    reject(reserve, "1.0.0")
    finish(state, reserve("1.0.1"), "1.0.1", "a", "installed")
    reject(reserve, "1.0.0", "OPS-1")
    with sqlite3.connect(state) as db:
        assert db.execute("SELECT version FROM history WHERE ticket='OPS-1'").fetchall() == [("1.0.0-rc.2",)]
    reject(journal, Path("history.db"), False)
    state.chmod(0o644)
    reject(journal, state, False)
    state.chmod(0o600)
    root.chmod(0o770)
    reject(journal, state, False)
    root.chmod(0o700)
    with patch("os.geteuid", return_value=os.getuid() + 1):
        reject(journal, state, False)
    (root / "link").symlink_to(state)
    reject(journal, root / "link", False)
    (root / "alias").symlink_to(root)
    reject(journal, root / "alias/history.db", False)
    os.link(state, root / "hardlink")
    reject(journal, state, False)
