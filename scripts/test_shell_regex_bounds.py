#!/usr/bin/env python3
"""Regression tests: shell regex repeat bounds stay portable, and setup.sh's token check still holds.

Purpose: Git Bash on Windows and musl (Alpine) cap a POSIX ERE repeat count at RE_DUP_MAX 255, so a pattern such
as ``{16,512}`` is an *invalid regex* there and a ``[[ =~ ]]`` test fails for every input. That stopped
``deploy/volunteer/setup.sh`` on Windows (PC run rd20). These tests keep every repeat bound in the shell scripts of
``deploy/`` and ``scripts/`` at 255 or below, and check the token rule that replaced the large bound.

Inputs: the repository's ``*.sh`` files (read only). Outputs: unittest results. Trust boundary: none crossed; the
scripts are our own source. The token test runs three helper lines of setup.sh in bash (``find_bash``: Git Bash on
Windows, never the WSL launcher) with fixed test values.

Security: the enrollment token check is an input allow-list (CWE-20); the test proves it still refuses too short,
too long and space-holding tokens after the change. Standard library only.
"""

import os
import pathlib
import re
import shutil
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent


def find_bash() -> str:
    """Return the bash that runs setup.sh: $P2P_TEST_BASH, else Git Bash on Windows, else bash on PATH ("" if none).

    SECURITY: on Windows, C:\\Windows\\System32\\bash.exe is the WSL launcher, which would test another machine's
    bash (and fails when WSL has no distribution, PC run of 2026-11-12); it is never used. Same rule as
    scripts/remote_gateway_e2e.py find_bash.
    """
    given = os.environ.get("P2P_TEST_BASH", "")
    if given:
        return given if pathlib.Path(given).is_file() else ""
    if os.name == "nt":
        git = pathlib.Path(os.environ.get("ProgramFiles", r"C:\Program Files")) / "Git" / "bin" / "bash.exe"
        if git.is_file():
            return str(git)
        found = shutil.which("bash") or ""
        return "" if "system32" in found.lower() else found
    return shutil.which("bash") or ""


BASH = find_bash()
# A repeat bound inside a quoted pattern: {n}, {n,} or {n,m}.
BOUND_RE = re.compile(r"\{([0-9]+)(?:,([0-9]*))?\}")
RE_DUP_MAX = 255


def shell_files():
    """Yield every shell script under deploy/ and scripts/ (no third-party trees)."""
    for top in ("deploy", "scripts"):
        for path in sorted((ROOT / top).rglob("*.sh")):
            if "node_modules" not in path.parts:
                yield path


class ShellRegexBounds(unittest.TestCase):
    def test_no_bound_above_re_dup_max(self):
        """No line that looks like a regex (``=~``, ``_re=``, ``grep -E``, ``match``) uses a bound over 255."""
        bad = []
        for path in shell_files():
            for no, line in enumerate(path.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
                code = line.split("#", 1)[0] if not line.lstrip().startswith("#") else ""
                if not re.search(r"=~|_re=|grep -E|match |check ", code):
                    continue
                for m in BOUND_RE.finditer(code):
                    nums = [int(x) for x in m.groups() if x]
                    if any(n > RE_DUP_MAX for n in nums):
                        bad.append(f"{path.relative_to(ROOT)}:{no}: {m.group(0)}")
        self.assertEqual(bad, [], "repeat bounds over RE_DUP_MAX 255 break Git Bash and musl")


@unittest.skipUnless(BASH, "no usable bash (set P2P_TEST_BASH to Git Bash's bash.exe on Windows)")
class SetupTokenRule(unittest.TestCase):
    """setup.sh's token_ok: 16-512 printable ASCII characters, no spaces."""

    @classmethod
    def setUpClass(cls):
        text = (ROOT / "deploy/volunteer/setup.sh").read_text(encoding="utf-8")
        keep = [l for l in text.splitlines()
                if l.startswith(("readonly token_re=", "match() ", "token_ok() "))]
        assert len(keep) == 3, keep
        cls.helpers = "export LC_ALL=C\n" + "\n".join(keep) + "\n"

    def ok(self, token):
        # SECURITY: the token is passed as an argument, never spliced into the script text (CWE-78).
        r = subprocess.run([BASH, "-c", self.helpers + 'token_ok "$1"', "t", token],
                           capture_output=True, text=True, timeout=10, check=False)
        self.assertEqual(r.stderr, "")
        return r.returncode == 0

    def test_lengths(self):
        self.assertFalse(self.ok("a" * 15))
        self.assertTrue(self.ok("a" * 16))
        self.assertTrue(self.ok("A-z_0~!" * 73 + "x"))  # 512 characters
        self.assertFalse(self.ok("a" * 513))

    def test_characters(self):
        self.assertFalse(self.ok("a" * 10 + " " + "b" * 10))
        self.assertFalse(self.ok("a" * 10 + "\t" + "b" * 10))
        self.assertFalse(self.ok("a" * 10 + "é" + "b" * 10))
        self.assertFalse(self.ok(""))


if __name__ == "__main__":
    unittest.main()
