#!/usr/bin/env python3
"""Unit tests for scripts/release.py (no Docker, git tag or key needed).

Covers the input checks that guard the release (version, image prefix and SHA256SUMS names,
including path-traversal attempts, CWE-22/CWE-88), the refusal to keep a signing key inside the
repository (CWE-540), and the hardening of the tool containers: no network unless asked, all
capabilities dropped, secrets passed by name only so their values never reach a command line
(CWE-214). Run: python3 -I scripts/test_release.py
"""
from __future__ import annotations

import importlib.util
import os
import tempfile
import unittest
from pathlib import Path
from unittest import mock

SCRIPT = Path(__file__).with_name("release.py")
SPEC = importlib.util.spec_from_file_location("release", SCRIPT)
if SPEC is None or SPEC.loader is None:
    raise RuntimeError("cannot load release.py")
R = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(R)


class Validation(unittest.TestCase):
    def test_versions(self):
        for good in ("v1.0.0", "v0.1.0", "v12.3.45", "v1.0.0-rc.1"):
            self.assertEqual(R.check_version(good), good)
        for bad in ("1.0.0", "v1.0", "v01.0.0", "v1.0.0-beta", "v1.0.0;rm", "--help", "v1.0.0\n"):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.check_version(bad)

    def test_prefixes(self):
        for good in ("p2p-ai", "ghcr.io/shatoshinakamoto/p2p-ai", "localhost:5000/p2p-ai"):
            self.assertEqual(R.check_prefix(good), good)
        for bad in ("P2P", "-x", "a//b", "a/../b", "a b", "ghcr.io/x/", ""):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.check_prefix(bad)

    def test_select_images(self):
        self.assertEqual(R.select_images(None), list(R.IMAGES))
        self.assertEqual(R.select_images("gateway, web"), ["gateway", "web"])
        with self.assertRaises(R.ReleaseError):
            R.select_images("gateway,evil")

    def test_sums_parsing_and_traversal(self):
        h = "a" * 64
        self.assertEqual(R.parse_sums(f"{h}  images/gateway.tar\n{h}  images.txt\n"),
                         [(h, "images/gateway.tar"), (h, "images.txt")])
        for bad in (f"{h}  ../etc/passwd", f"{h}  /abs/path", f"{h}  a/../../b", f"{h}  C:\\x",
                    f"{'z' * 64}  ok.txt", f"{h} one-space.txt", ""):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.parse_sums(bad)

    def test_key_dir_inside_repo_refused(self):
        with self.assertRaises(R.ReleaseError):
            R.key_dir(str(R.ROOT / "keys"))
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(R.key_dir(d), Path(d).resolve())

    def test_weak_password_refused(self):
        with mock.patch.dict(os.environ, {"COSIGN_PASSWORD": "short"}):
            with self.assertRaises(R.ReleaseError):
                R.require_password()


class ToolContainer(unittest.TestCase):
    def capture(self, **kw):
        with mock.patch.object(R, "run", return_value="") as run:
            R.tool_run("cosign", ["version"], [(Path("/tmp/k"), "/keys", True)], **kw)
        return run.call_args[0][0]

    def test_offline_and_hardened_by_default(self):
        cmd = self.capture()
        self.assertIn("--network", cmd)
        self.assertEqual(cmd[cmd.index("--network") + 1], "none")
        for flag in ("--cap-drop", "--read-only", "--security-opt"):
            self.assertIn(flag, cmd)
        self.assertIn(f"type=bind,source={Path('/tmp/k')},target=/keys,readonly", cmd)
        self.assertIn(R.TOOL_IMAGES["cosign"], cmd)
        self.assertIn("@sha256:", R.TOOL_IMAGES["cosign"])

    def test_network_only_when_asked(self):
        self.assertNotIn("none", self.capture(network=True))

    def test_secret_passed_by_name_only(self):
        secret = "do-not-leak-this-passphrase"
        with mock.patch.dict(os.environ, {"COSIGN_PASSWORD": secret}):
            cmd = self.capture(env_names=("COSIGN_PASSWORD",), child_env=dict(os.environ))
        self.assertIn("COSIGN_PASSWORD", cmd)
        self.assertFalse(any(secret in part for part in cmd))


if __name__ == "__main__":
    unittest.main()
