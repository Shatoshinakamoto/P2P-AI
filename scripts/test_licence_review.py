#!/usr/bin/env python3
"""Unit tests for scripts/licence_review.py: SPDX evaluation, normalisation of untrusted licence text,
Go licence fingerprints, the npm collector, accepted exceptions and Markdown escaping.

Security focus: malformed or hostile licence strings must never come out "allowed" (fail closed), and
package metadata must not inject Markdown or HTML into the generated report (CWE-116). Standard library only.
"""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import licence_review as L  # noqa: E402


class Evaluate(unittest.TestCase):
    def test_simple_ids(self):
        self.assertEqual(L.evaluate("MIT"), "allowed")
        self.assertEqual(L.evaluate("MPL-2.0"), "conditional")
        self.assertEqual(L.evaluate("GPL-3.0-only"), "denied")
        self.assertEqual(L.evaluate("Some-Custom-1.0"), "review")

    def test_or_takes_the_best_and_and_the_worst(self):
        self.assertEqual(L.evaluate("MIT OR GPL-3.0-only"), "allowed")
        self.assertEqual(L.evaluate("MIT AND GPL-3.0-only"), "denied")
        self.assertEqual(L.evaluate("Apache-2.0 AND LGPL-3.0-or-later"), "conditional")
        self.assertEqual(L.evaluate("(MIT OR Apache-2.0) AND Unicode-3.0"), "allowed")

    def test_malformed_is_review_never_allowed(self):
        for bad in ("", "MIT AND", "(MIT", "MIT)", "OR MIT", "MIT MIT", "( )"):
            self.assertEqual(L.evaluate(L.normalise(bad) if bad else bad), "review", bad)


class Normalise(unittest.TestCase):
    def test_aliases_and_slash(self):
        self.assertEqual(L.normalise("Apache 2.0"), "Apache-2.0")
        self.assertEqual(L.normalise("MIT/Apache-2.0"), "MIT OR Apache-2.0")
        self.assertEqual(L.normalise("MIT/X11"), "MIT OR X11")
        self.assertEqual(L.normalise("Apache-2.0 WITH LLVM-exception"), "Apache-2.0-WITH-LLVM-exception")

    def test_hostile_text_is_reduced_to_tokens(self):
        out = L.normalise("MIT <script>alert(1)</script> | `x`")
        self.assertNotIn("<", out)
        self.assertNotIn("|", out)
        self.assertNotIn("`", out)
        self.assertNotEqual(L.evaluate(out), "allowed")  # extra tokens make it malformed, so review

    def test_length_capped(self):
        self.assertLessEqual(len(L.normalise("MIT " * 1000)), L.MAX_LICENCE_LEN)


class Fingerprint(unittest.TestCase):
    def test_known_texts(self):
        self.assertEqual(L.fingerprint("Apache License\n   Version 2.0, January 2004"), "Apache-2.0")
        self.assertEqual(L.fingerprint("Permission is hereby granted, free of charge, to any person obtaining a copy"), "MIT")
        self.assertEqual(L.fingerprint("GNU AFFERO GENERAL PUBLIC LICENSE Version 3"), "AGPL-3.0-only")
        self.assertEqual(L.fingerprint("Neither the name of Google Inc. nor the names of its contributors"), "BSD-3-Clause")
        self.assertEqual(L.fingerprint("all rights reserved"), "")


class NpmCollector(unittest.TestCase):
    def test_reads_lockfile_v3(self):
        lock = {"lockfileVersion": 3, "packages": {
            "": {"name": "root", "license": "Apache-2.0"},
            "node_modules/a": {"version": "1.0.0", "license": "MIT"},
            "node_modules/b": {"version": "2.0.0", "dev": True, "license": {"type": "ISC"}},
            "node_modules/c": {"version": "3.0.0"},
            "packages/ws": {"link": True},
        }}
        with tempfile.TemporaryDirectory() as d:
            p = Path(d, "package-lock.json")
            p.write_text(json.dumps(lock))
            pkgs = L.collect_npm("x", p)
        by = {p.name: p for p in pkgs}
        self.assertEqual(set(by), {"a", "b", "c"})  # root and workspace links skipped
        self.assertTrue(by["b"].dev)
        self.assertEqual(by["b"].licence, "ISC")
        L.apply_policy(pkgs, {})
        self.assertEqual(by["c"].verdict, "review")  # no licence found -> review, never allowed


class Policy(unittest.TestCase):
    def test_accepted_exception(self):
        pkgs = [L.Package("x", "npm", "odd", "1", ""), L.Package("x", "npm", "gpl", "1", "GPL-3.0-only")]
        with tempfile.TemporaryDirectory() as d:
            f = Path(d, "acc.txt")
            f.write_text("# comment\nnpm odd vendored inside a MIT package, 2026-11-17\n")
            L.apply_policy(pkgs, L.load_accepted(f))
        self.assertEqual(pkgs[0].verdict, "accepted")
        self.assertIn("vendored", pkgs[0].note)
        self.assertEqual(pkgs[1].verdict, "denied")

    def test_markdown_escape(self):
        self.assertEqual(L._md("a|b<c>`d`"), "a\\|b\\<c\\>\\`d\\`")

    def test_requirements_pattern(self):
        self.assertIsNotNone(L._REQ_RE.match("cryptography==50.0.2 \\"))
        self.assertIsNone(L._REQ_RE.match("evil/../x==1"))
        self.assertIsNone(L._REQ_RE.match("x>=1"))


if __name__ == "__main__":
    unittest.main()
