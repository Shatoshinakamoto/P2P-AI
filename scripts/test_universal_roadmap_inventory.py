"""Tests for scripts/universal_roadmap_inventory.py (the universal roadmap census).

Covers: status classification, checkbox parsing, HTTP-status tables skipped, code
fences ignored, the CWE-22 guard on source links, control/bidi characters removed
from output (CWE-117), and that the committed totals are current (--check).
Run: python3 -m unittest scripts/test_universal_roadmap_inventory.py
"""
import importlib.util
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("uri", HERE / "universal_roadmap_inventory.py")
uri = importlib.util.module_from_spec(spec)
sys.modules["uri"] = uri  # dataclasses look the module up by name
spec.loader.exec_module(uri)


class ClassifyTests(unittest.TestCase):
    def test_emoji_and_words(self):
        self.assertEqual(uri.classify("✅ shipped"), "done")
        self.assertEqual(uri.classify("\U0001F7E1"), "partial")
        self.assertEqual(uri.classify("❌"), "open")
        self.assertEqual(uri.classify("**Built 2026-12-05 (NR-1)**: nodes"), "done")
        self.assertEqual(uri.classify("Proposed"), "open")
        self.assertEqual(uri.classify("Deferred: later"), "deferred")
        self.assertEqual(uri.classify("Workspace sync (L2) **built**."), "done")
        self.assertEqual(uri.classify("whatever"), "unmarked")

    def test_clean_strips_control_and_bidi(self):
        self.assertEqual(uri.clean("a‮b\x1b[31mc"), "ab[31mc")
        self.assertTrue(len(uri.clean("x" * 500)) <= uri.MAX_TEXT)


class ScanTests(unittest.TestCase):
    def test_scan_counts_checkboxes_and_status_tables(self):
        md = (
            "- [x] one\n- [~] two\n- [ ] three\n- [-] four\n"
            "```\n- [ ] in a fence\n```\n"
            "| Id | Status |\n|---|---|\n| A | Done |\n| B | Open |\n\n"
            "| Code | Status | Meaning |\n|---|---|---|\n| `x` | 403 | ref |\n"
        )
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "a.md"
            p.write_text(md, encoding="utf-8")
            states = [e.state for e in uri.scan(p, "a.md", "C")]
        self.assertEqual(states, ["done", "partial", "open", "deferred", "done", "open"])

    def test_safe_path_refuses_escape(self):
        self.assertIsNone(uri.safe_path("../../../../etc/passwd", uri.ROOT / "docs" / "roadmap"))
        self.assertIsNotNone(uri.safe_path("../MASTER-TODO.md", uri.ROOT / "docs" / "roadmap"))


class CommittedOutputTests(unittest.TestCase):
    def test_committed_totals_are_current(self):
        self.assertEqual(uri.main(["--check"]), 0, "run scripts/universal_roadmap_inventory.py")


if __name__ == "__main__":
    unittest.main()
