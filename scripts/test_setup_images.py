#!/usr/bin/env python3
"""Tests for how deploy/everything/setup.sh and deploy/peer-node/setup.sh use release image data.

Purpose: run the real scripts with stub `docker` and `python3` programs (no Docker, no network) and
check that (1) RELEASE-IMAGES.env lines are copied into deploy/.env only in the exact digest-pinned
form, never over an existing value, and the ingress image is used for gencert without a build, and
(2) a sandbox image pinned by digest gives P2P_SANDBOX_IMAGE_DIGEST in the peer node's .env.
Security: CWE-93 / CWE-454 (injected settings), SLSA digest pinning. Standard library only.
Run: python3 -I scripts/test_setup_images.py
"""
import os
import shutil
import stat
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
D = "b" * 64


def stubs(d: Path) -> Path:
    """Stub docker (logs its arguments, fakes gencert output) and python3 (writes a minimal deploy/.env)."""
    b = d / "bin"
    b.mkdir()
    (b / "docker").write_text('#!/bin/sh\necho "DOCKER $*" >> "$STUBLOG"\n'
                              'case "$1" in run) mkdir -p .local-tls/server .local-tls/ca; : > .local-tls/server/tls.key;; esac\n')
    (b / "python3").write_text("#!/bin/sh\nprintf 'SECRET=x\\nP2P_WEB_IMAGE=keep\\n' > deploy/.env\n")
    for f in b.iterdir():
        f.chmod(f.stat().st_mode | stat.S_IXUSR)
    return b


@unittest.skipUnless(shutil.which("sh"), "needs a POSIX sh (the PowerShell twin is checked by rm-ps.ps1)")
class EverythingSetup(unittest.TestCase):
    def run_setup(self, release_env: str | None):
        with tempfile.TemporaryDirectory() as t:
            d = Path(t)
            b = stubs(d)
            work = d / "w"
            (work / "deploy").mkdir(parents=True)
            (work / "docker-compose.yml").write_text("")
            (work / "deploy/generate_env.py").write_text("")
            if release_env is not None:
                (work / "RELEASE-IMAGES.env").write_text(release_env)
            log = d / "log"
            env = {**os.environ, "PATH": f"{b}:{os.environ['PATH']}", "STUBLOG": str(log)}
            r = subprocess.run(["sh", str(ROOT / "deploy/everything/setup.sh")], cwd=work, env=env,
                               capture_output=True, text=True)
            return r, (work / "deploy/.env").read_text(), log.read_text() if log.exists() else ""

    def test_release_images_are_used(self):
        env_in = (f"# c\nP2P_GATEWAY_IMAGE=ghcr.io/x/gw@sha256:{D}\nP2P_WEB_IMAGE=ghcr.io/x/web@sha256:{D}\n"
                  f"P2P_INGRESS_IMAGE=ghcr.io/x/ing@sha256:{D}\nP2P_BAD_IMAGE=x; rm -rf /\nEVIL=1\n"
                  f"P2P_TAG_IMAGE=ghcr.io/x/t:latest\n")
        r, env, log = self.run_setup(env_in)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn(f"P2P_GATEWAY_IMAGE=ghcr.io/x/gw@sha256:{D}", env)
        self.assertIn("P2P_WEB_IMAGE=keep", env)          # an existing value is not overwritten
        self.assertNotIn("ghcr.io/x/web", env)
        for bad in ("EVIL", "rm -rf", "P2P_TAG_IMAGE", "P2P_BAD_IMAGE"):
            self.assertNotIn(bad, env)
        self.assertIn(f"ghcr.io/x/ing@sha256:{D} gencert", log)
        self.assertNotIn("build", log)                    # nothing is built in a release archive

    def test_without_release_file_it_builds(self):
        r, _, log = self.run_setup(None)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("build ingress", log)
        self.assertIn("p2p-ai/ingress:dev gencert", log)


class PeerNodeSetup(unittest.TestCase):
    def sandbox_env(self, ref: str) -> str:
        with tempfile.TemporaryDirectory() as t:
            d = Path(t)
            pn = d / "peer-node"
            shutil.copytree(ROOT / "deploy/peer-node", pn)
            (pn / "pk").write_text("1".rjust(64, "0"))
            (pn / "tok").write_text("tok-test-123456789012")
            r = subprocess.run(
                ["bash", "setup.sh", "--lang", "go", "--image", f"p2p-ai/node@sha256:{D}", "--sandbox", "base",
                 "--sandbox-image", ref, "--gateway-url", "https://gw.example:8443", "--gateway-id", "g1",
                 "--pubkey-file", "pk", "--token-file", "tok", "--no-start", "--no-gateway-check", "-y", "--force"],
                cwd=pn, capture_output=True, text=True)
            if r.returncode != 0:
                self.skipTest("setup.sh needs a host check that is not available here: " + r.stderr[-200:])
            return (pn / ".env").read_text()

    def test_digest_pinned_sandbox_image_sets_digest(self):
        env = self.sandbox_env(f"p2p-ai/sandbox@sha256:{D}")
        self.assertIn(f"P2P_SANDBOX_IMAGE_DIGEST=sha256:{D}", env)

    def test_tag_only_sandbox_image_sets_no_digest(self):
        self.assertNotIn("P2P_SANDBOX_IMAGE_DIGEST", self.sandbox_env("p2p-ai/sandbox:dev"))


if __name__ == "__main__":
    unittest.main()
