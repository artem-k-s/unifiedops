#!/usr/bin/env python3
"""Self-test for ARCH-19 CI tooling.

Runs the standard-library unit tests for the classifier, evidence rules and
documentation checks. Cheap (a few seconds, no network, no Docker) and is the
first thing the CI levels execute, so a broken classifier cannot silently
mis-classify changes.
"""

from __future__ import annotations

import subprocess
import sys
import unittest
from pathlib import Path

TESTS_DIR = Path(__file__).resolve().parent / "tests"


def main() -> int:
    loader = unittest.TestLoader()
    suite = loader.discover(str(TESTS_DIR), pattern="test_*.py")
    result = unittest.TextTestRunner(verbosity=2).run(suite)
    return 0 if result.wasSuccessful() else 1


if __name__ == "__main__":
    sys.exit(main())
