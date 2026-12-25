#!/usr/bin/env python3
"""Unit tests for the ARCH-19 change classifier (stdlib only)."""

import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

import classify  # noqa: E402


def files(*paths, status="M"):
    return [{"status": status, "path": p, "blob": "a" * 40} for p in paths]


def result_for(paths):
    return classify.classify_paths(files(*paths), classify.load_rules())


class ClassifierTests(unittest.TestCase):
    def test_documentation_only(self):
        result = result_for(["docs/ARCHITECTURE_BASELINE.md", "README.md", "AGENTS.md"])
        self.assertTrue(result["flags"]["docs_only"])
        self.assertEqual(result["levels"], ["docs"])

    def test_release_notes_are_a_release_input(self):
        result = result_for(["docs/releases/0.1.0-rc.1.md"])
        self.assertFalse(result["flags"]["docs_only"])
        self.assertIn("release", result["levels"])

    def test_protocol_documents_are_code_inputs(self):
        result = result_for(["docs/protocols/agent.proto"])
        self.assertFalse(result["flags"]["docs_only"])
        self.assertIn("code", result["levels"])

    def test_api_contract_documents_are_code_inputs(self):
        result = result_for(["docs/api/control-plane-rest-api.md"])
        self.assertFalse(result["flags"]["docs_only"])

    def test_code_change_requires_product_jobs(self):
        result = result_for(["control-plane-go/internal/auth/auth.go"])
        self.assertFalse(result["flags"]["docs_only"])
        for level in ("code", "security", "release"):
            self.assertIn(level, result["levels"])

    def test_mixed_change_is_not_docs_only(self):
        result = result_for(["docs/README.md", "infra-agent-go/cmd/agent/main.go"])
        self.assertFalse(result["flags"]["docs_only"])
        self.assertIn("code", result["levels"])
        self.assertIn("docs", result["areas"])

    def test_ci_change_is_not_docs_only_and_requires_security(self):
        result = result_for([".github/workflows/quality.yml"])
        self.assertFalse(result["flags"]["docs_only"])
        self.assertIn("ci", result["levels"])
        self.assertIn("security", result["levels"])

    def test_deployment_change_requires_deployment_job(self):
        result = result_for(["go-deployment/docker-compose.production.yml"])
        self.assertIn("deployment", result["levels"])
        self.assertIn("security", result["levels"])

    def test_unknown_path_forces_all_levels(self):
        result = result_for(["weird/unknown.bin"])
        self.assertEqual(result["levels"], classify.LEVEL_ORDER)
        self.assertFalse(result["flags"]["docs_only"])

    def test_fingerprint_is_stable_and_order_independent(self):
        first = result_for(["docs/A.md", "docs/B.md"])
        second = classify.classify_paths(
            list(reversed(files("docs/A.md", "docs/B.md"))), classify.load_rules()
        )
        self.assertEqual(first["fingerprint"], second["fingerprint"])

    def test_fingerprint_changes_with_content(self):
        first = classify.classify_paths(files("docs/A.md"), classify.load_rules())
        changed = [{"status": "M", "path": "docs/A.md", "blob": "b" * 40}]
        second = classify.classify_paths(changed, classify.load_rules())
        self.assertNotEqual(first["fingerprint"], second["fingerprint"])

    def test_empty_change_set_is_not_docs_only(self):
        result = classify.classify_paths([], classify.load_rules())
        self.assertFalse(result["flags"]["docs_only"])
        self.assertEqual(result["levels"], classify.LEVEL_ORDER)

    def test_rules_schema_is_present(self):
        rules = json.loads(
            (Path(__file__).resolve().parents[3] / "ci" / "classification-rules.json").read_text(
                encoding="utf-8"
            )
        )
        self.assertEqual(rules["schema_version"], 1)
        self.assertIn("unknown", rules["forbidden_docs_only_areas"])


if __name__ == "__main__":
    unittest.main()
