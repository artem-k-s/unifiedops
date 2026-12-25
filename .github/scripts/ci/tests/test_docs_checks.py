#!/usr/bin/env python3
"""Unit tests for the documentation checks (stdlib only)."""

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

import docs_checks  # noqa: E402


def write(directory: Path, name: str, text: str) -> Path:
    path = directory / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    return path


def git(repo: Path, *args: str) -> None:
    subprocess.check_call(["git", "-C", str(repo), *args], stdout=subprocess.DEVNULL)


class DocsChecksTests(unittest.TestCase):
    def test_missing_link_is_detected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            document = write(root, "docs/a.md", "[файл](missing.md)\n")
            self.assertTrue(docs_checks.check_links(["[файл](missing.md)"], document))

    def test_existing_link_and_anchor_are_accepted(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write(root, "docs/b.md", "# B\n")
            document = root / "docs" / "a.md"
            self.assertEqual(
                docs_checks.check_links(["[b](b.md#x)", "[s](https://example.org)"], document),
                [],
            )

    def test_unbalanced_fence_is_detected_for_new_document(self):
        with tempfile.TemporaryDirectory() as tmp:
            document = write(Path(tmp), "a.md", "```\ncode\n")
            self.assertIn("unbalanced code fence", docs_checks.check_markdown(document))

    def test_balanced_fence_and_headings_are_accepted(self):
        with tempfile.TemporaryDirectory() as tmp:
            document = write(Path(tmp), "a.md", "# A\n\n## B\n\n```\nx\n```\n")
            self.assertEqual(docs_checks.check_markdown(document), [])

    def test_heading_jump_is_detected_for_new_document(self):
        with tempfile.TemporaryDirectory() as tmp:
            document = write(Path(tmp), "a.md", "# A\n\n### C\n")
            self.assertTrue(
                any("heading level jump" in p for p in docs_checks.check_markdown(document))
            )

    def test_possible_secret_in_added_line_is_detected(self):
        self.assertTrue(docs_checks.check_secrets(["token ghp_" + "a" * 30]))

    def test_clean_lines_have_no_secret_findings(self):
        self.assertEqual(docs_checks.check_secrets(["Обычный текст без секретов."]), [])

    def test_metadata_header_is_required_for_new_canonical_docs(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            document = write(root, "docs/policy.md", "# Политика\n")
            self.assertTrue(any("missing metadata" in p for p in docs_checks.check_header(document, root)))
            good = write(
                root,
                "docs/policy2.md",
                "# Политика\n\n- status: TO-BE\n- applies_to: strategy-2027\n- last_verified: 2026-12-25\n",
            )
            self.assertEqual(docs_checks.check_header(good, root), [])

    def test_historical_documents_are_exempt(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            document = write(root, "docs/FEATURES.md", "# Возможности\n")
            self.assertEqual(docs_checks.check_header(document, root), [])


class ScopedRunTests(unittest.TestCase):
    """A modified legacy document must not fail an unrelated documentation PR."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = Path(self.tmp.name)
        git(self.repo, "init", "-q")
        git(self.repo, "config", "user.email", "ci@example.org")
        git(self.repo, "config", "user.name", "ci")
        # Legacy document with pre-existing issues: no metadata, no trailing newline.
        (self.repo / "docs").mkdir()
        (self.repo / "docs" / "legacy.md").write_text("# Legacy\n\ntext", encoding="utf-8")
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-q", "-m", "base")
        self.base = subprocess.check_output(
            ["git", "-C", str(self.repo), "rev-parse", "HEAD"], text=True
        ).strip()

    def tearDown(self):
        self.tmp.cleanup()

    def commit(self, message: str) -> str:
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-q", "-m", message)
        return subprocess.check_output(
            ["git", "-C", str(self.repo), "rev-parse", "HEAD"], text=True
        ).strip()

    def test_modified_legacy_document_passes(self):
        legacy = self.repo / "docs" / "legacy.md"
        legacy.write_text("# Legacy\n\ntext\n\nНовый абзац.\n", encoding="utf-8")
        head = self.commit("update legacy")
        result = docs_checks.run(self.repo, self.base, head)
        self.assertTrue(result["ok"], result)
        self.assertEqual(result["checked"], 1)

    def test_broken_link_in_added_line_fails(self):
        legacy = self.repo / "docs" / "legacy.md"
        legacy.write_text("# Legacy\n\n[m](missing.md)\n", encoding="utf-8")
        head = self.commit("add broken link")
        result = docs_checks.run(self.repo, self.base, head)
        self.assertFalse(result["ok"])

    def test_new_document_without_metadata_fails(self):
        (self.repo / "docs" / "new.md").write_text("# New\n", encoding="utf-8")
        head = self.commit("add new doc")
        result = docs_checks.run(self.repo, self.base, head)
        self.assertFalse(result["ok"])

    def test_new_document_with_metadata_passes(self):
        (self.repo / "docs" / "new.md").write_text(
            "# New\n\n- status: TO-BE\n- applies_to: strategy-2027\n- last_verified: 2026-12-25\n",
            encoding="utf-8",
        )
        head = self.commit("add good doc")
        result = docs_checks.run(self.repo, self.base, head)
        self.assertTrue(result["ok"], result)

    def test_non_markdown_documentation_is_covered_by_secret_scan(self):
        (self.repo / "LICENSE").write_text("Apache License\n", encoding="utf-8")
        head = self.commit("update license")
        result = docs_checks.run(self.repo, self.base, head)
        self.assertTrue(result["ok"], result)
        self.assertEqual(result["checked"], 0)
        self.assertIn("LICENSE", result["non_markdown"])

    def test_no_documents_means_failure(self):
        (self.repo / "code.txt").write_text("x\n", encoding="utf-8")
        head = self.commit("non-doc change")
        result = docs_checks.run(self.repo, self.base, head)
        self.assertFalse(result["ok"])


if __name__ == "__main__":
    unittest.main()
