#!/usr/bin/env python3
"""test_container_engine.py: unit tests for scripts/container_engine.py (Docker or Podman choice).

Purpose
    Checks the engine choice that scripts/p2p.py and the release scripts share: the allow-list, the auto
    order (Docker first, owner's choice E1), the fallback when nothing is installed, the Podman shim detection
    and the rootless-Podman user mapping. Nothing is executed: shutil.which and subprocess.run are mocked.

Security
    Malicious P2P_CONTAINER_ENGINE values (paths, extra arguments, shell text) must be refused and never come
    back as a command (CWE-78, CWE-88).

Run: python3 -m pytest -q scripts/test_container_engine.py
"""
from __future__ import annotations

import subprocess
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import container_engine as E  # noqa: E402


def done(code: int = 0, out: str = "") -> subprocess.CompletedProcess:
    return subprocess.CompletedProcess([], code, stdout=out, stderr="")


class Choose(unittest.TestCase):
    def setUp(self):
        E._cache.clear()

    def which(self, *present):
        return mock.patch.object(E.shutil, "which", side_effect=lambda c: f"/usr/bin/{c}" if c in present else None)

    def test_bad_values_are_refused(self):
        for bad in ("/usr/bin/docker", "docker --privileged", "podman;id", "nerdctl", "../podman", "DOCKER2"):
            with self.subTest(bad=bad), self.which("docker", "podman"):
                with self.assertRaises(E.EngineError) as ctx:
                    E.choose(bad)
                self.assertNotIn(bad, str(ctx.exception))  # SECURITY: never echoed (CWE-117)

    def test_bad_value_from_environment_is_refused(self):
        with self.which("docker"), mock.patch.dict(E.os.environ, {E.ENV_NAME: "sh -c id"}):
            with self.assertRaises(E.EngineError):
                E.choose()

    def test_explicit_choice(self):
        with self.which("docker", "podman"):
            self.assertEqual(E.choose("podman"), "podman")
            self.assertEqual(E.choose(" Docker "), "docker")

    def test_explicit_choice_not_installed(self):
        with self.which("docker"):
            with self.assertRaises(E.EngineError):
                E.choose("podman")
            self.assertEqual(E.choose("podman", fallback="docker"), "docker")

    def test_auto_prefers_a_running_docker(self):
        with self.which("docker", "podman"), mock.patch.object(E.subprocess, "run", return_value=done(0)) as run:
            self.assertEqual(E.choose("auto"), "docker")
        self.assertEqual(run.call_args_list[0][0][0], ["docker", "info"])

    def test_auto_takes_podman_when_docker_does_not_answer(self):
        answers = {"docker": done(1), "podman": done(0)}
        with self.which("docker", "podman"), \
                mock.patch.object(E.subprocess, "run", side_effect=lambda a, **k: answers[a[0]]):
            self.assertEqual(E.choose("auto"), "podman")

    def test_auto_with_nothing_running_takes_the_first_installed(self):
        with self.which("podman"), mock.patch.object(E.subprocess, "run", return_value=done(1)):
            self.assertEqual(E.choose("auto"), "podman")

    def test_nothing_installed(self):
        with self.which():
            with self.assertRaises(E.EngineError):
                E.choose("auto")
            self.assertEqual(E.choose("auto", fallback="docker"), "docker")


class Flavor(unittest.TestCase):
    def test_podman_shim_counts_as_podman(self):
        with mock.patch.object(E.subprocess, "run", return_value=done(0, "podman version 5.6.2\n")):
            self.assertEqual(E.flavor("docker"), "podman")
        with mock.patch.object(E.subprocess, "run", return_value=done(0, "Docker version 29.9.2, build x\n")):
            self.assertEqual(E.flavor("docker"), "docker")
        self.assertEqual(E.flavor("podman"), "podman")

    def test_compose_and_env(self):
        self.assertEqual(E.compose("podman"), ["podman", "compose"])
        self.assertEqual(E.child_env({})["PODMAN_COMPOSE_WARNING_LOGS"], "false")

    @unittest.skipUnless(hasattr(E.os, "getuid"), "POSIX only")
    def test_rootless_podman_keeps_the_callers_uid(self):
        with mock.patch.object(E, "flavor", return_value="podman"), mock.patch.object(E.os, "getuid", return_value=1000):
            self.assertEqual(E.userns_args("podman"), ["--userns=keep-id"])
        with mock.patch.object(E, "flavor", return_value="podman"), mock.patch.object(E.os, "getuid", return_value=0):
            self.assertEqual(E.userns_args("podman"), [])
        with mock.patch.object(E, "flavor", return_value="docker"):
            self.assertEqual(E.userns_args("docker"), [])


class TmpfsOwner(unittest.TestCase):
    def test_engine_specific_option(self):
        with mock.patch.object(E, "flavor", return_value="docker"):
            self.assertEqual(E.tmpfs_owner(10002, 10001, "docker"), "uid=10002,gid=10001")
        with mock.patch.object(E, "flavor", return_value="podman"):
            self.assertEqual(E.tmpfs_owner(10002, 10001, "podman"), "U")

    def test_only_integers(self):
        # SECURITY: option text must never reach the mount string (CWE-88).
        for bad in (("1,exec", 1), (1, "1,suid"), (-1, 0), (True, 0), (1.5, 0)):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                E.tmpfs_owner(*bad, "docker")


class ShellHelper(unittest.TestCase):
    """scripts/container-engine.sh, the sourced helper for the shell test scripts (W5).

    Fake `docker` / `podman` programs on a private PATH print their name and arguments, so the test sees which
    engine ran without a real engine. SECURITY: values outside the allow-list must stop the caller with exit 2
    and never be echoed (CWE-78, CWE-117).
    """

    HELPER = Path(__file__).resolve().parent / "container-engine.sh"

    def run_helper(self, engines: dict, value: str | None, body: str = 'echo "ctr=$P2P_CTR"; docker run x "a b"'):
        import os
        import tempfile
        with tempfile.TemporaryDirectory() as d:
            for name, info_ok in engines.items():
                f = Path(d) / name
                f.write_text(f'#!/bin/sh\nif [ "$1" = info ]; then exit {0 if info_ok else 1}; fi\n'
                             f'printf "{name}"; for a in "$@"; do printf " [%s]" "$a"; done; echo\n')
                f.chmod(0o755)
            for tool in ("bash", "tr", "timeout", "dirname", "printf", "cat"):
                real = subprocess.run(["sh", "-c", f"command -v {tool}"], capture_output=True, text=True).stdout.strip()
                if real.startswith("/") and not (Path(d) / tool).exists():
                    (Path(d) / tool).symlink_to(real)
            env = {"PATH": d}
            if value is not None:
                env["P2P_CONTAINER_ENGINE"] = value
            script = f'set -euo pipefail; . "{self.HELPER}"; {body}'
            return subprocess.run([str(Path(d) / "bash"), "-c", script], env=env, capture_output=True, text=True)

    def test_auto_prefers_docker_then_podman(self):
        r = self.run_helper({"docker": True, "podman": True}, None)
        self.assertIn("ctr=docker", r.stdout)
        self.assertIn("docker [run] [x] [a b]", r.stdout)
        r = self.run_helper({"docker": False, "podman": True}, "auto")
        self.assertIn("ctr=podman", r.stdout)
        # The docker function runs podman with the same arguments, one word each.
        self.assertIn("podman [run] [x] [a b]", r.stdout)

    def test_auto_without_answers_takes_first_installed(self):
        r = self.run_helper({"podman": False}, None)
        self.assertIn("ctr=podman", r.stdout)
        r = self.run_helper({}, None, body='echo "ctr=$P2P_CTR"')
        self.assertIn("ctr=docker", r.stdout)

    def test_explicit_choice_and_children_follow(self):
        r = self.run_helper({"docker": True, "podman": True}, "PODMAN",
                            body='echo "ctr=$P2P_CTR env=$P2P_CONTAINER_ENGINE logs=$PODMAN_COMPOSE_WARNING_LOGS"; '
                                 'bash -c \'docker ps\'')
        self.assertIn("ctr=podman env=podman logs=false", r.stdout)
        self.assertIn("podman [ps]", r.stdout)

    def test_bad_values_are_refused_and_not_echoed(self):
        for bad in ("/usr/bin/docker", "docker --privileged", "podman;id", "nerdctl", "$(id)"):
            with self.subTest(bad=bad):
                r = self.run_helper({"docker": True, "podman": True}, bad, body="echo reached")
                self.assertEqual(r.returncode, 2)
                self.assertNotIn("reached", r.stdout)
                self.assertNotIn(bad, r.stderr)


if __name__ == "__main__":
    unittest.main()
