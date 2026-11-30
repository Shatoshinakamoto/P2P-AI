#!/usr/bin/env python3
"""Tests for scripts/volunteer_options.py (the options list behind the desktop app and setup.sh).

Purpose: prove that the checker passes the real deploy/volunteer/options.json and catches every kind of drift
or unsafe entry: a flag setup.sh does not have, a setup.sh flag the list forgets, choices or ranges that differ
from setup.sh's own validation, a pattern that differs from setup.sh's *_re, markup in a hint (CWE-79), an
unknown Compose profile, a secret with a default, and a stale generated page.
Security: each mutation is a copy in memory; nothing on disk is changed except a temporary page path.
Run: python3 -I scripts/test_volunteer_options.py   (standard library only)
"""
import copy
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import volunteer_options as vo  # noqa: E402  (path set just above)


class VolunteerOptions(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.doc = vo.load(vo.OPTIONS)
        cls.src = vo.SETUP.read_text(encoding="utf-8")

    def problems(self, doc: dict, src: str = "") -> list:
        return vo.check(doc, src or self.src)

    def opt(self, doc: dict, oid: str) -> dict:
        return next(o for o in doc["options"] if o["id"] == oid)

    def assert_caught(self, doc: dict, needle: str, src: str = "") -> None:
        errs = self.problems(doc, src)
        self.assertTrue(any(needle in e for e in errs), f"{needle!r} not in {errs}")

    def test_real_file_passes(self) -> None:
        self.assertEqual(self.problems(self.doc), [])

    def test_unknown_flag(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "browser")["flag"] = "--chromium"
        self.assert_caught(d, "is not an option of setup.sh")

    def test_forgotten_setup_flag(self) -> None:
        d = copy.deepcopy(self.doc)
        d["options"] = [o for o in d["options"] if o["id"] != "serve-nodes"]
        self.assert_caught(d, "setup.sh options not in options.json: ['--serve-nodes']")

    def test_new_setup_flag_must_be_listed(self) -> None:
        src = self.src.replace("        --force) force=1; shift ;;", "        --force) force=1; shift ;;\n        --turbo) shift ;;")
        self.assert_caught(copy.deepcopy(self.doc), "['--turbo']", src)

    def test_choice_drift(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "web")["choices"].append({"value": "everything", "label": "Everything"})
        self.assert_caught(d, "differ from setup.sh's")

    def test_range_drift(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "windows-ram")["range"]["max"] = 512
        self.assert_caught(d, "range differs")

    def test_pattern_drift(self) -> None:
        d = copy.deepcopy(self.doc)
        d["patterns"]["name"] = "^.*$"
        self.assert_caught(d, "pattern name differs")

    def test_markup_in_hint(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "ollama")["hint"] = "<img src=x onerror=alert(1)>"
        self.assert_caught(d, "hint must be")

    def test_unknown_profile(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "linux")["profiles"] = ["linux-everything"]
        self.assert_caught(d, "is not in the Compose files")

    def test_secret_default(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "token")["default"] = "0123456789abcdef"
        self.assert_caught(d, "a secret never has a default")

    def test_default_not_a_choice(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "gpu")["default"] = "intel"
        self.assert_caught(d, "default is not one of the choices")

    def test_preset_value_must_pass_pattern(self) -> None:
        # SECURITY (ADR-032 phase 1): a preset button may only fill in a value setup.sh would accept (CWE-20).
        d = copy.deepcopy(self.doc)
        self.opt(d, "stun-servers")["presets"][0]["value"] = "stun:stun.l.google.com:19302;rm -rf /"
        self.assert_caught(d, "value does not match pattern stun_list")

    def test_preset_markup_in_label(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "stun-servers")["presets"][0]["label"] = "<img src=x onerror=alert(1)>"
        self.assert_caught(d, "preset label must be")

    def test_preset_only_on_text_with_pattern(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "browser")["presets"] = [{"label": "On", "value": "1"}]
        self.assert_caught(d, "presets need a text option with a pattern")

    def test_tandemforge_template_is_four_servers(self) -> None:
        pr = self.opt(self.doc, "stun-servers")["presets"][0]
        self.assertEqual(pr["label"], "Use TandemForge template")
        self.assertEqual(len(pr["value"].split(",")), 4)

    def test_master_switch_warns_when_off(self) -> None:
        # ADR-037 (2026-11-30): off by default (opt in); the cost of staying off is shown, and STUN does not need it.
        o = self.opt(self.doc, "master")
        self.assertEqual(o["default"], "off")
        self.assertEqual([w["is"] for w in o["warns"]], ["off"])
        self.assertIn("port forwarding", o["warns"][0]["text"])
        self.assertIn("STUN", o["warns"][0]["text"])

    def test_stun_public_by_default(self) -> None:
        # ADR-037: public STUN servers unless the person picks their own or off; the typed list only for custom, and
        # the operators who see the address are named in the hint (CWE-359).
        o = self.opt(self.doc, "stun")
        self.assertEqual(o["default"], "public")
        self.assertEqual(sorted(c["value"] for c in o["choices"]), ["custom", "off", "public"])
        self.assertIn("Google", next(c["hint"] for c in o["choices"] if c["value"] == "public"))
        self.assertEqual(self.opt(self.doc, "stun-servers")["requires"], [{"option": "stun", "is": "custom"}])

    def test_warning_must_be_plain_and_a_choice(self) -> None:
        d = copy.deepcopy(self.doc)
        self.opt(d, "master")["warns"][0]["text"] = "<script>x</script>"
        self.assert_caught(d, "warning text must be")
        d = copy.deepcopy(self.doc)
        self.opt(d, "master")["warns"][0]["is"] = "maybe"
        self.assert_caught(d, "is not a choice")

    def test_render_check_detects_stale_page(self) -> None:
        with tempfile.TemporaryDirectory() as t:
            old = vo.PAGE
            try:
                vo.PAGE = Path(t) / "page.md"
                vo.PAGE.write_text("stale\n", encoding="utf-8")
                self.assertEqual(vo.main(["render", "--check"]), 1)
                self.assertEqual(vo.main(["render"]), 0)
                self.assertEqual(vo.main(["render", "--check"]), 0)
            finally:
                vo.PAGE = old

    def test_render_marks_experimental_and_opens(self) -> None:
        page = vo.render(self.doc)
        self.assertIn("**Experimental.**", page)
        self.assertIn("**Opens:**", page)
        self.assertIn("`--token-stdin` or `--token-file`", page)


if __name__ == "__main__":
    unittest.main(verbosity=2)
