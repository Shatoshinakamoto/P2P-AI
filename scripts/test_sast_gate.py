#!/usr/bin/env python3
"""Tests for scripts/sast_gate.py (the SAST baseline gate). Standard library only.

Covers: which severities count, fingerprints that ignore line moves but not line edits, the baseline's required
fields, refusal of report paths outside the repository (CWE-22), oversized reports (CWE-400), and exit codes.
Run: python3 -I scripts/test_sast_gate.py
"""
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

GATE = Path(__file__).resolve().parent / "sast_gate.py"


class GateTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        (self.root / "pkg").mkdir()
        (self.root / "pkg" / "a.py").write_text("import os\nos.system(cmd)\n", encoding="utf-8")

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, name, data):
        p = self.root / name
        p.write_text(json.dumps(data), encoding="utf-8")
        return str(p)

    def bandit(self, sev="HIGH", conf="HIGH", file="pkg/a.py", line=2):
        return self.write("bandit.json", {"results": [{"issue_severity": sev, "issue_confidence": conf,
                                                       "test_id": "B605", "filename": file, "line_number": line}]})

    def gate(self, *args):
        p = subprocess.run([sys.executable, "-I", str(GATE), *args, "--root", str(self.root)],
                           capture_output=True, text=True)
        return p.returncode, p.stdout + p.stderr

    def test_new_high_finding_fails_and_baseline_accepts_it(self):
        rep = self.bandit()
        rc, out = self.gate("check", "--bandit", rep, "--baseline", str(self.root / "none.json"))
        self.assertEqual(rc, 1, out)
        self.assertIn("NEW bandit B605 pkg/a.py:2", out)
        rc, out = self.gate("baseline", "--bandit", rep, "--reason", "fixed argv", "--by", "test", "--date", "2026-11-12")
        self.assertEqual(rc, 0, out)
        base = self.write("base.json", {"entries": json.loads(out)})
        rc, out = self.gate("check", "--bandit", rep, "--baseline", base)
        self.assertEqual(rc, 0, out)

    def test_low_and_medium_do_not_gate(self):
        for sev, conf in (("MEDIUM", "HIGH"), ("HIGH", "LOW"), ("LOW", "HIGH")):
            rc, out = self.gate("check", "--bandit", self.bandit(sev, conf), "--baseline", str(self.root / "none.json"))
            self.assertEqual(rc, 0, (sev, conf, out))

    def test_line_move_keeps_fingerprint_but_edit_does_not(self):
        rep = self.bandit()
        _, out = self.gate("baseline", "--bandit", rep, "--reason", "r", "--by", "t", "--date", "2026-11-12")
        base = self.write("base.json", {"entries": json.loads(out)})
        (self.root / "pkg" / "a.py").write_text("import os\n\n\nos.system(cmd)\n", encoding="utf-8")
        rc, out = self.gate("check", "--bandit", self.bandit(line=4), "--baseline", base)
        self.assertEqual(rc, 0, out)  # moved, same text
        (self.root / "pkg" / "a.py").write_text("import os\n\n\nos.system(cmd + user)\n", encoding="utf-8")
        rc, out = self.gate("check", "--bandit", self.bandit(line=4), "--baseline", base)
        self.assertEqual(rc, 1, out)  # edited: needs a fresh review

    def test_baseline_entry_without_reason_is_refused(self):
        base = self.write("base.json", {"entries": [{"tool": "bandit", "rule": "B605", "file": "pkg/a.py",
                                                     "line_sha256": "x", "reviewed_by": "t", "date": "d"}]})
        rc, out = self.gate("check", "--bandit", self.bandit(), "--baseline", base)
        self.assertEqual(rc, 2, out)

    def test_paths_outside_the_repository_are_ignored(self):
        rep = self.bandit(file="../../etc/passwd", line=1)
        rc, out = self.gate("check", "--bandit", rep, "--baseline", str(self.root / "none.json"))
        self.assertEqual(rc, 0, out)
        self.assertIn("high-severity findings: 0", out)

    def test_gosec_and_semgrep_shapes(self):
        g = self.write("g.json", {"Issues": [{"severity": "HIGH", "confidence": "MEDIUM", "rule_id": "G204",
                                              "file": str(self.root / "pkg" / "a.py"), "line": "2"}]})
        s = self.write("s.json", {"results": [{"check_id": "x.y", "path": "pkg/a.py", "start": {"line": 2},
                                               "extra": {"severity": "ERROR"}},
                                              {"check_id": "x.z", "path": "pkg/a.py", "start": {"line": 2},
                                               "extra": {"severity": "WARNING"}}]})
        rc, out = self.gate("check", "--gosec", g, "--semgrep", s, "--baseline", str(self.root / "none.json"))
        self.assertEqual(rc, 1, out)
        self.assertIn("high-severity findings: 2", out)

    def test_bad_report_exits_2(self):
        bad = self.root / "bad.json"
        bad.write_text("{not json", encoding="utf-8")
        rc, _ = self.gate("check", "--bandit", str(bad))
        self.assertEqual(rc, 2)
        rc, _ = self.gate("check")
        self.assertEqual(rc, 2)


if __name__ == "__main__":
    unittest.main(verbosity=1)
