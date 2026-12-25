#!/usr/bin/env python3
"""Unit tests for the ARCH-19 Verified Evidence rules (stdlib only)."""

import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

import evidence  # noqa: E402

SHA = "a" * 40
FP = "f" * 64
TREE = "t" * 40


def record(**overrides):
    payload = {
        "schema_version": 1,
        "level": "code",
        "status": "EXECUTED_PASS",
        "sha": SHA,
        "fingerprint": FP,
        "combined_tree": TREE,
        "recorded_at": "2026-12-25T00:00:00Z",
    }
    payload.update(overrides)
    return payload


class EvidenceTests(unittest.TestCase):
    def test_strict_executed_pass_is_accepted(self):
        self.assertEqual(evidence.validate_record(record(), SHA, FP, TREE), [])

    def test_failed_status_is_rejected(self):
        problems = evidence.validate_record(record(status="EXECUTED_FAIL"), SHA, FP, TREE)
        self.assertTrue(any("not acceptable" in p for p in problems))

    def test_pending_and_invalidated_are_rejected(self):
        for status in ("REQUIRED_PENDING", "INVALIDATED"):
            problems = evidence.validate_record(record(status=status), SHA, FP, TREE)
            self.assertTrue(problems)

    def test_not_applicable_requires_justification(self):
        problems = evidence.validate_record(record(status="NOT_APPLICABLE"), SHA, FP, TREE)
        self.assertTrue(any("justification" in p for p in problems))
        ok = evidence.validate_record(
            record(status="NOT_APPLICABLE", justification="docs-only change"), SHA, FP, TREE
        )
        self.assertEqual(ok, [])

    def test_reused_verified_requires_source_and_matching_inputs(self):
        base = record(status="REUSED_VERIFIED", reused_from={"sha": "", "run": "", "inputs_match": False})
        problems = evidence.validate_record(base, SHA, FP, TREE)
        self.assertTrue(any("source sha" in p for p in problems))
        self.assertTrue(any("proven input match" in p for p in problems))

        good = record(
            status="REUSED_VERIFIED",
            reused_from={"sha": "b" * 40, "run": "123", "inputs_match": True},
        )
        self.assertEqual(evidence.validate_record(good, SHA, FP, TREE), [])

    def test_reused_verified_keeps_original_sha(self):
        same = record(
            status="REUSED_VERIFIED",
            reused_from={"sha": SHA, "run": "1", "inputs_match": True},
        )
        problems = evidence.validate_record(same, SHA, FP, TREE)
        self.assertTrue(any("original source sha" in p for p in problems))

    def test_sha_fingerprint_and_tree_mismatch_are_detected(self):
        self.assertTrue(evidence.validate_record(record(sha="c" * 40), SHA, FP, TREE))
        self.assertTrue(evidence.validate_record(record(fingerprint="x"), SHA, FP, TREE))
        self.assertTrue(evidence.validate_record(record(combined_tree="y"), SHA, FP, TREE))

    def test_missing_required_evidence_blocks_gate(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "summary.json"
            code = evidence.main(
                [
                    "validate",
                    "--dir",
                    tmp,
                    "--require",
                    "docs,code",
                    "--expected-sha",
                    SHA,
                    "--out",
                    str(out),
                ]
            )
            self.assertEqual(code, 1)
            summary = json.loads(out.read_text(encoding="utf-8"))
            self.assertFalse(summary["ok"])
            self.assertEqual(summary["levels"]["docs"], "REQUIRED_PENDING")

    def test_level_must_match_required_level(self):
        problems = evidence.validate_record(record(level="docs"), SHA, FP, TREE, required_level="code")
        self.assertTrue(any("level mismatch" in p for p in problems))

    def test_schema_version_is_validated(self):
        problems = evidence.validate_record(record(schema_version=99), SHA, FP, TREE)
        self.assertTrue(any("schema_version" in p for p in problems))

    def test_required_fingerprint_and_tree_must_not_be_empty(self):
        empty = record(fingerprint="", combined_tree="")
        problems = evidence.validate_record(
            empty, SHA, "", "", require_fingerprint=True, require_tree=True
        )
        self.assertTrue(any("fingerprint is required" in p for p in problems))
        self.assertTrue(any("combined tree is required" in p for p in problems))

    def test_empty_require_fails_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            code = evidence.main(["validate", "--dir", tmp, "--require", ""])
            self.assertEqual(code, 2)
    def test_complete_evidence_passes(self):
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp) / "evidence"
            directory.mkdir()
            (directory / "docs.json").write_text(
                json.dumps(record(level="docs")), encoding="utf-8"
            )
            code = evidence.main(
                [
                    "validate",
                    "--dir",
                    str(directory),
                    "--require",
                    "docs",
                    "--expected-sha",
                    SHA,
                    "--expected-fingerprint",
                    FP,
                    "--expected-combined-tree",
                    TREE,
                ]
            )
            self.assertEqual(code, 0)


if __name__ == "__main__":
    unittest.main()
