#!/usr/bin/env python3
"""Tests for deploy/volunteer/setup.ps1, the Windows launcher that runs setup.sh in Git Bash.

Purpose: check, on Windows, that the launcher finds Git Bash, passes every option through unchanged and keeps
setup.sh's exit codes, and that it refuses unsafe token options and the WSL bash.exe. Only option paths that
stop before setup.sh touches Docker are used (--help and refusals), so the test needs no Docker daemon and changes
nothing on the machine.
Inputs: none. It runs Windows PowerShell 5.1 (powershell.exe) and, when installed, PowerShell 7 (pwsh.exe).
Trust boundaries exercised: operator options (CWE-20, CWE-88), the token never on the command line (CWE-214),
untrusted search path for bash (CWE-427).
Security: no secret is used; the token values are fixed dummy text that setup refuses before reading them.
Run: python -I scripts/test_volunteer_setup_ps1.py   (standard library only; skips everything off Windows)
"""
import os
import shutil
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
PS1 = ROOT / "deploy" / "volunteer" / "setup.ps1"
SHELLS = [s for s in ("powershell.exe", "pwsh.exe") if shutil.which(s)] if os.name == "nt" else []


def run(shell: str, *args: str, env_extra: dict = None) -> subprocess.CompletedProcess:
    """Run setup.ps1 with args under the given PowerShell; returns the completed process (60 s cap)."""
    env = dict(os.environ)
    env.pop("P2P_BASH", None)
    env.update(env_extra or {})
    cmd = [shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", str(PS1), *args]
    return subprocess.run(cmd, capture_output=True, text=True, timeout=60, env=env)


@unittest.skipUnless(SHELLS, "Windows with PowerShell only")
class Launcher(unittest.TestCase):
    def test_help_comes_from_setup_sh(self) -> None:
        for sh in SHELLS:
            with self.subTest(shell=sh):
                r = run(sh, "--help")
                self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
                self.assertIn("--role", r.stdout)
                self.assertIn("--ollama", r.stdout)

    def test_setup_exit_codes_pass_through(self) -> None:
        for sh in SHELLS:
            with self.subTest(shell=sh):
                self.assertEqual(run(sh, "--role", "relay").returncode, 2)          # unknown value: setup.sh exit 2
                self.assertEqual(run(sh, "--role", "gateway").returncode, 1)        # needs --public-host: exit 1

    def test_option_with_space_stays_one_argument(self) -> None:
        for sh in SHELLS:
            with self.subTest(shell=sh):
                r = run(sh, "--name", "two words")
                self.assertEqual(r.returncode, 2, r.stdout + r.stderr)             # one invalid --name value
                self.assertIn("--name", r.stdout + r.stderr)

    def test_token_options_refused_before_bash(self) -> None:
        for sh in SHELLS:
            with self.subTest(shell=sh):
                for args in (["--token", "dummy-not-a-secret"], ["--enroll-token", "dummy-not-a-secret"],
                             ["--token=dummy-not-a-secret"], ["--token-stdin"]):
                    r = run(sh, *args)
                    self.assertEqual(r.returncode, 2, r.stdout + r.stderr)
                    self.assertIn("setup.ps1:", r.stderr)
                    self.assertNotIn("dummy-not-a-secret", r.stdout + r.stderr)

    def test_stderr_redirected_keeps_setup_exit_code(self) -> None:
        # PowerShell 5.1 wraps a native program's stderr in error records when it is redirected; the launcher must
        # still return setup.sh's own exit code (here 1 from an error message on stderr), not stop with its own.
        for sh in SHELLS:
            with self.subTest(shell=sh):
                cmd = [sh, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
                       f"& '{PS1}' --role gateway *> $null; exit $LASTEXITCODE"]
                r = subprocess.run(cmd, capture_output=True, text=True, timeout=60)
                self.assertEqual(r.returncode, 1, r.stdout + r.stderr)

    def test_wsl_bash_refused(self) -> None:
        wsl = os.path.join(os.environ.get("SystemRoot", r"C:\Windows"), "System32", "bash.exe")
        for sh in SHELLS:
            with self.subTest(shell=sh):
                r = run(sh, "--help", env_extra={"P2P_BASH": wsl})
                self.assertEqual(r.returncode, 3, r.stdout + r.stderr)
                self.assertIn("P2P_BASH", r.stderr)


if __name__ == "__main__":
    unittest.main(verbosity=2)
