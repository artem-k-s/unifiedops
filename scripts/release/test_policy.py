"""Exercise release reservations independently of the signed payload fixtures."""
import sqlite3
import tempfile
from pathlib import Path
from types import SimpleNamespace

from verify import authorize


with tempfile.TemporaryDirectory() as temp:
    state = Path(temp) / "history.db"

    def reserve(version, sha="a", rollback=None, bootstrap=False, reject=False):
        try:
            authorize(SimpleNamespace(state=state, target="linux-amd64", version=version,
                                      commit=sha, rollback=rollback, bootstrap=bootstrap))
        except SystemExit:
            if not reject:
                raise
        else:
            if reject:
                raise AssertionError(version)

    reserve("1.0.0-rc.2", bootstrap=True)
    reserve("1.0.0-rc.10")
    reserve("1.0.0")
    reserve("1.0.0+other", reject=True)
    reserve("1.0.0-rc.2", reject=True)
    reserve("1.0.0-rc.2", "b", "OPS-1", reject=True)
    reserve("1.0.0-rc.2", rollback="OPS-1")
    reserve("1.0.0", reject=True)
    reserve("1.0.1")
    reserve("1.0.0", rollback="OPS-1", reject=True)
    with sqlite3.connect(state) as db:
        assert db.execute("SELECT version FROM history WHERE ticket='OPS-1'").fetchall() == [("1.0.0-rc.2",)]
