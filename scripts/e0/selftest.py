#!/usr/bin/env python3
"""Self-test for the E0 harness: registry integrity and selector behaviour."""

from __future__ import annotations

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent
CHECKS = ROOT / "checks"
EXPECTED = [
    "B-01", "B-02", "B-03", "B-04", "B-05", "B-06", "B-07", "B-08", "B-09", "B-10",
    "B-11", "B-12", "B-13", "B-14", "B-15", "B-16", "B-17", "B-18", "B-19", "B-20",
]


class RegistryTests(unittest.TestCase):
    def test_all_checks_present(self):
        found = sorted(path.parent.name for path in CHECKS.glob("*/meta.json"))
        self.assertEqual(found, EXPECTED)

    def test_meta_is_complete_and_consistent(self):
        budget = 0
        for meta_path in sorted(CHECKS.glob("*/meta.json")):
            meta = json.loads(meta_path.read_text(encoding="utf-8"))
            name = meta_path.parent.name
            self.assertEqual(meta["id"], name)
            self.assertIn(meta["stream"], {"A", "B", "C"})
            self.assertTrue(meta["title"])
            self.assertIn("runner_minutes_limit", meta)
            budget += int(meta["runner_minutes_limit"])
            self.assertTrue((meta_path.parent / "check.sh").exists())
        # Approved E0 budget: 280 runner minutes; B-06 raised to 8 min by owner decision -> 283 (hard limit 300).
        self.assertEqual(budget, 283)

    def test_selector_all_and_subset(self):
        out = subprocess.check_output(
            [sys.executable, str(ROOT / "select.py"), ""], text=True, encoding="utf-8"
        )
        self.assertIn("matrix=[" + ",".join('"' + item + '"' for item in EXPECTED) + "]", out.replace(" ", ""))

        out = subprocess.check_output(
            [sys.executable, str(ROOT / "select.py"), "B-01,B-07"], text=True, encoding="utf-8"
        )
        self.assertIn('ids=B-01,B-07', out)

    def test_selector_rejects_unknown(self):
        result = subprocess.run(
            [sys.executable, str(ROOT / "select.py"), "B-99"], capture_output=True, text=True
        )
        self.assertEqual(result.returncode, 2)


if __name__ == "__main__":
    unittest.main()
