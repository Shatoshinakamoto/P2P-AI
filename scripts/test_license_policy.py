#!/usr/bin/env python3
"""Tests for scripts/license_policy.py (license-aware routing reference rules, ADR-056).

Run: python3 -I scripts/test_license_policy.py   (standard library only; no network)
The MIT and ISC texts below are the license texts themselves, which their own terms allow to be copied verbatim.
"""

import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import license_policy as lp  # noqa: E402

MIT = """MIT License

Copyright (c) [year] [fullname]

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
"""

ISC = """ISC License

Copyright (c) [year] [fullname]

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
"""


def templates():
    return {"MIT": lp.Template(lp.words(MIT), lp.bigrams(MIT)), "ISC": lp.Template(lp.words(ISC), lp.bigrams(ISC))}


class SPDX(unittest.TestCase):
    def test_parse_shapes(self):
        self.assertEqual(lp.parse_spdx("MIT"), ("id", "MIT"))
        self.assertEqual(lp.parse_spdx("GPL-3.0-or-later"), ("id", "GPL-3.0"))
        self.assertEqual(lp.parse_spdx("MIT OR Apache-2.0"), ("or", ("id", "MIT"), ("id", "Apache-2.0")))
        # AND binds tighter than OR (SPDX annex D).
        self.assertEqual(lp.parse_spdx("MIT OR GPL-2.0 AND BSD-3-Clause"),
                         ("or", ("id", "MIT"), ("and", ("id", "GPL-2.0"), ("id", "BSD-3-Clause"))))
        self.assertEqual(lp.parse_spdx("(GPL-2.0-only WITH Classpath-exception-2.0)"), ("id", "GPL-2.0"))

    def test_refuses_bad_input(self):
        for bad in ["", "MIT OR", "(MIT", "MIT)", "MIT AND AND ISC", "M;T", "x" * 300, " OR ".join(["MIT"] * 20),
                    "MIT WITH"]:
            with self.assertRaises(lp.SPDXError, msg=bad):
                lp.parse_spdx(bad)


class Policies(unittest.TestCase):
    def test_defaults_fail_closed(self):
        p = lp.Policy()
        self.assertTrue(p.commercial)
        self.assertTrue(p.forbidden() & lp.NC)
        self.assertTrue(p.forbidden() & lp.UNKNOWN)
        self.assertTrue(p.forbidden() & lp.NO_HOST)
        self.assertNotIn("unknown", p.accept)

    def test_no_host_always_forbidden(self):
        # A shared-network node serving strangers is a hosted service: MNPL forbids it whatever the user ticks.
        p = lp.Policy(commercial=False, accept=frozenset(lp.GROUPS))
        self.assertFalse(lp.check(p, "codestral:22b").allowed)
        self.assertIn("NO_HOST", lp.check(p, "codestral:22b").reasons[0])

    def test_commercial_refuses_noncommercial(self):
        p = lp.policy_for_project("MIT")
        for m in ("qwen2.5:3b", "qwen2.5-coder:3b", "codestral:22b", "jina-embeddings-v3"):
            self.assertFalse(lp.check(p, m).allowed, m)
        for m in ("qwen2.5:7b", "phi4:14b", "llama3.2:1b", "gemma3:12b", "gemma4:31b"):
            self.assertTrue(lp.check(p, m).allowed, m)

    def test_same_family_different_license(self):
        # The trap: qwen2.5:3b is Qwen Research (non-commercial), qwen2.5:7b is Apache-2.0.
        p = lp.policy_for_project("Apache-2.0")
        self.assertFalse(lp.check(p, "qwen2.5:3b").allowed)
        self.assertTrue(lp.check(p, "qwen2.5:7b").allowed)

    def test_copyleft_suggests_but_does_not_default_strict(self):
        p = lp.policy_for_project("GPL-3.0-or-later")
        self.assertTrue(p.suggest_strict)
        self.assertFalse(p.strict_open)
        self.assertTrue(lp.check(p, "llama3.2:1b").allowed)
        self.assertFalse(lp.policy_for_project("LGPL-3.0").suggest_strict)  # library exception
        self.assertTrue(lp.policy_for_project("MPL-2.0").suggest_strict)
        self.assertFalse(lp.policy_for_project("MIT").suggest_strict)

    def test_strict_open_refuses_use_policies(self):
        p = lp.Policy("GPL-3.0", True, False, True, frozenset(lp.GROUPS) - {"unknown", "non-commercial"})
        for m in ("llama3.2:1b", "gemma3:12b", "starcoder2:15b", "qwen2.5:72b"):
            self.assertFalse(lp.check(p, m).allowed, m)
        self.assertTrue(lp.check(p, "qwen2.5:7b").allowed)

    def test_spdx_and_or_semantics(self):
        self.assertTrue(lp.policy_for_project("MIT AND GPL-3.0").suggest_strict)  # must satisfy both
        self.assertFalse(lp.policy_for_project("MIT OR GPL-3.0").suggest_strict)  # may pick MIT

    def test_training_on_outputs(self):
        p = lp.Policy("MIT", True, True, False, frozenset(lp.GROUPS) - {"unknown", "non-commercial"})
        self.assertFalse(lp.check(p, "gemma3:12b").allowed)  # distillation = Model Derivative
        v = lp.check(p, "llama3.2:1b")
        self.assertTrue(v.allowed)  # naming duty only: allowed, obligation reported
        self.assertIn("NAMING", v.obligations)

    def test_unknown_model_fail_closed(self):
        p = lp.policy_for_project("MIT")
        v = lp.check(p, "some-new-model:7b")
        self.assertFalse(v.allowed)
        opt_in = lp.Policy(accept=frozenset(lp.GROUPS))
        self.assertTrue(lp.check(opt_in, "some-new-model:7b").allowed)

    def test_job_needs_every_stage(self):
        p = lp.policy_for_project("MIT")
        self.assertFalse(lp.check_job(p, ["qwen2.5:3b", "qwen2.5:7b"]).allowed)
        self.assertTrue(lp.check_job(p, ["qwen2.5:0.5b", "qwen2.5:7b"]).allowed)
        self.assertFalse(lp.check_job(p, ["qwen2.5:7b", "jina-embeddings-v3"]).allowed)
        self.assertIn("ATTRIB", lp.check_job(p, ["llama3.2:1b", "qwen2.5:7b"]).obligations)

    def test_every_model_entry_is_well_formed(self):
        seen = set()
        for m in lp.MODELS:
            self.assertNotIn(m.model, seen)
            seen.add(m.model)
            self.assertIn(m.group, lp.GROUPS)
            self.assertTrue(m.source)
            if m.group == "permissive":
                self.assertEqual(m.bits, 0, m.model)
            if m.group == "non-commercial":
                self.assertTrue(m.bits & lp.NC, m.model)


class Capacity(unittest.TestCase):
    def test_mm1(self):
        self.assertAlmostEqual(lp.mm1_wait_factor(0.5, 1.0), 1.0)
        self.assertAlmostEqual(lp.mm1_wait_factor(0.5, 0.85), (0.5 / 0.85) / (1 - 0.5 / 0.85))
        self.assertEqual(lp.mm1_wait_factor(0.5, 0.45), float("inf"))
        self.assertEqual(lp.mm1_wait_factor(0.5, 0.0), float("inf"))

    def test_share(self):
        self.assertAlmostEqual(lp.admissible_share(lp.policy_for_project("MIT")), 17 / 21)
        self.assertAlmostEqual(lp.admissible_share(lp.policy_for_project("MIT"), {"qwen2.5:7b": 3, "qwen2.5:3b": 1}),
                               0.75)


class Detection(unittest.TestCase):
    def test_dice(self):
        a = frozenset({"a", "b"})
        self.assertEqual(lp.dice(a, a), 100.0)
        self.assertEqual(lp.dice(a, frozenset({"c"})), 0.0)
        self.assertEqual(lp.dice(frozenset(), frozenset()), 0.0)

    def test_classify_with_templates(self):
        t = templates()
        filled = MIT.replace("[year]", "2026").replace("[fullname]", "Ada Lovelace")
        sid, how = lp.classify_text(filled, t)
        self.assertEqual(sid, "MIT", how)
        self.assertEqual(lp.classify_text(ISC, t)[0], "ISC")
        self.assertEqual(lp.classify_text("All rights reserved. Do not copy.", t)[0], "")

    def test_word_scrambling_is_not_mit(self):
        # Same words, wrong order: the word set matches, bigrams do not (licensee issue #602).
        scrambled = " ".join(sorted(MIT.split()))
        self.assertGreater(lp.dice(lp.words(scrambled), lp.words(MIT)), 98)
        self.assertNotEqual(lp.classify_text(scrambled, templates())[0], "MIT")

    def test_ambiguous_goes_to_user(self):
        t = {"A": lp.Template(lp.words(MIT), lp.bigrams(MIT)), "B": lp.Template(lp.words(MIT), lp.bigrams(MIT))}
        sid, how = lp.classify_text(MIT, t)
        self.assertEqual(sid, "")
        self.assertIn("ambiguous", how)

    def test_phrase_rules(self):
        self.assertEqual(lp.classify_text(MIT)[0], "MIT")
        self.assertEqual(lp.classify_text(ISC)[0], "ISC")
        self.assertEqual(lp.classify_text("GNU AFFERO GENERAL PUBLIC LICENSE Version 3, 19 November 2007")[0], "AGPL-3.0")
        self.assertEqual(lp.classify_text("GNU GENERAL PUBLIC LICENSE Version 3, 29 June 2007")[0], "GPL-3.0")

    def test_detect_directory(self):
        with tempfile.TemporaryDirectory() as d:
            with open(os.path.join(d, "LICENSE"), "w") as f:
                f.write(MIT)
            with open(os.path.join(d, "package.json"), "w") as f:
                f.write('{"name": "x", "license": "MIT"}')
            found = lp.detect(d, templates())
            self.assertEqual(lp.decide(found), ("MIT", "detected"))
            with open(os.path.join(d, "Cargo.toml"), "w") as f:
                f.write('[package]\nname = "x"\nlicense = "Apache-2.0"\n')
            sid, why = lp.decide(lp.detect(d, templates()))
            self.assertEqual(sid, "proprietary")  # conflicting signals: ask, never guess
            self.assertIn("conflicting", why)

    def test_spdx_header_and_bad_manifest(self):
        with tempfile.TemporaryDirectory() as d:
            with open(os.path.join(d, "COPYING"), "w") as f:
                f.write("SPDX-License-Identifier: GPL-3.0-or-later\n\nsee below")
            with open(os.path.join(d, "package.json"), "w") as f:
                f.write('{"license": "SEE LICENSE IN ;rm"}')
            found = lp.detect(d)
            self.assertIn(("COPYING", "GPL-3.0-or-later", "SPDX-License-Identifier"), found)
            self.assertIn("package.json", [f[0] for f in found if f[1] == "NOASSERTION"])

    def test_no_license_is_proprietary(self):
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(lp.decide(lp.detect(d))[0], "proprietary")

    def test_refuses_symlinks_and_big_files(self):
        with tempfile.TemporaryDirectory() as d, tempfile.TemporaryDirectory() as outside:
            secret = os.path.join(outside, "secret")
            with open(secret, "w") as f:
                f.write(MIT)
            os.symlink(secret, os.path.join(d, "LICENSE"))
            with open(os.path.join(d, "COPYING"), "w") as f:
                f.write("x" * (lp.MAX_FILE + 1))
            self.assertEqual(lp.detect(d), [])


class Report(unittest.TestCase):
    def test_report_runs(self):
        out = lp.report(None, None)
        self.assertIn("## 2. Presets × models", out)
        self.assertIn("qwen2.5:3b", out)

    def test_facts_file_is_current(self):
        # deploy/model-licenses.json is generated from MODELS; a drift means someone edited one side only.
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        with open(os.path.join(root, "deploy", "model-licenses.json"), encoding="utf-8") as f:
            self.assertEqual(f.read().rstrip("\n"), lp.facts_json())
        import json
        d = json.loads(lp.facts_json())
        self.assertEqual(d["models"]["codestral:22b"]["licence"], "mnpl-0.1")
        self.assertNotIn("starcoder2:15b", d["models"])  # bigcode-openrail-m has no registry id: stays unknown


if __name__ == "__main__":
    unittest.main()
