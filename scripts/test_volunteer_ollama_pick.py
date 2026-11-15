#!/usr/bin/env python3
"""Tests for how deploy/volunteer/setup.sh picks the Ollama path (restructure step 1: host Ollama first).

Purpose: run the real setup.sh, in a throw-away copy of deploy/volunteer, with stub `docker`, `curl`,
`nvidia-smi` and `ss` programs (no Docker, no network, no GPU) and check which Ollama it picks and what it
warns about:
  * auto + Docker Desktop + an Ollama on 127.0.0.1 -> the host Ollama through ollama-guard, even with NVIDIA;
  * auto + a native Linux engine: an Ollama on the bridge address -> host; on 127.0.0.1 only -> bundled, with
    the OLLAMA_HOST hint that never suggests 0.0.0.0;
  * auto + no host Ollama -> bundled (with the NVIDIA overlay when nvidia-smi finds a GPU);
  * --ollama bundled wins over a host Ollama; --host-ollama is still accepted as --ollama host;
  * warnings: a missing model on the host, an old host version, an Ollama on all addresses;
  * bad values are refused, and the engine's bridge address is used only when it is a private IPv4 address.
Trust boundaries exercised: values from the Docker engine and from the host Ollama's answers (CWE-20, CWE-918).
Security: the setup runs in a temporary folder; the token file is a random test value, never a real secret.
Run: python3 -I scripts/test_volunteer_ollama_pick.py   (standard library only)
"""
import os
import secrets
import shutil
import stat
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SETUP_DIR = ROOT / "deploy" / "volunteer"

# Stub docker: answers only the questions setup asks before --no-start; everything else succeeds silently.
DOCKER = r"""#!/bin/sh
case "$*" in
  "compose version --short") echo "2.29.1" ;;
  "info --format {{.OperatingSystem}}") echo "${FAKE_ENGINE}" ;;
  "network inspect bridge --format {{range .IPAM.Config}}{{.Gateway}}{{end}}") echo "${FAKE_BRIDGE}" ;;
  "version --format {{.Server.Os}} {{.Server.Version}}") echo "linux 27.3.1" ;;
  "version --format {{.Server.Os}}") echo "linux" ;;
  "info --format {{.MemTotal}}") echo "17179869184" ;;
esac
exit 0
"""
# Stub curl: the last argument is the URL; FAKE_OLLAMA lists base URLs that answer, FAKE_TAGS the models.
CURL = r"""#!/bin/sh
for a in "$@"; do url="$a"; done
for base in ${FAKE_OLLAMA}; do
  case "$url" in
    "$base/api/version") printf '{"version":"%s"}' "${FAKE_VERSION:-0.40.13}"; exit 0 ;;
    "$base/api/tags") printf '{"models":[%s]}' "${FAKE_TAGS}"; exit 0 ;;
  esac
done
exit 7
"""
NVIDIA = r"""#!/bin/sh
[ -n "${FAKE_NVIDIA}" ] || exit 9
case "$*" in
  "-L") echo "GPU 0: Test GPU" ;;
  *) echo "Test GPU, 24576" ;;
esac
"""
SS = r"""#!/bin/sh
echo "LISTEN 0 4096 ${FAKE_LISTEN:-127.0.0.1}:11434 0.0.0.0:*"
"""


class OllamaPick(unittest.TestCase):
    """Each test runs setup.sh in remote mode (no TLS generation) with --no-start --no-build --no-probe."""

    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="volunteer-ollama-"))
        # A copy of the folder so setup writes .env and secrets/ there, never into the repository.
        self.dir = self.tmp / "deploy" / "volunteer"
        shutil.copytree(SETUP_DIR, self.dir, ignore=shutil.ignore_patterns(".env", "secrets", "gateway", "tls"))
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        for name, body in (("docker", DOCKER), ("curl", CURL), ("nvidia-smi", NVIDIA), ("ss", SS)):
            f = self.bin / name
            f.write_text(body)
            f.chmod(f.stat().st_mode | stat.S_IXUSR)
        self.token = self.tmp / "token"
        self.token.write_text(secrets.token_hex(24))
        self.token.chmod(0o600)

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp, ignore_errors=True)

    def run_setup(self, *extra: str, **fake: str) -> subprocess.CompletedProcess:
        env = {
            "PATH": f"{self.bin}:{os.environ.get('PATH', '/usr/bin:/bin')}",
            "HOME": str(self.tmp),
            "FAKE_ENGINE": fake.get("engine", "Docker Desktop"),
            "FAKE_BRIDGE": fake.get("bridge", "172.17.0.1"),
            "FAKE_OLLAMA": fake.get("ollama", ""),
            "FAKE_TAGS": fake.get("tags", '{"name":"llama3.2:1b"},{"name":"qwen2.5-coder:7b"}'),
            "FAKE_VERSION": fake.get("version", "0.40.13"),
            "FAKE_NVIDIA": fake.get("nvidia", ""),
            "FAKE_LISTEN": fake.get("listen", "127.0.0.1"),
        }
        args = ["bash", str(self.dir / "setup.sh"), "--gateway-url", "https://gw.example.org:8090",
                "--gateway-id", "gw1", "--pubkey", "a" * 64, "--token-file", str(self.token),
                "--linux", "off", "--no-start", "--no-build", "--no-probe", *extra]
        return subprocess.run(args, env=env, capture_output=True, text=True, timeout=60, cwd=self.tmp)

    def env_file(self) -> str:
        return (self.dir / ".env").read_text()

    def assert_host(self, r: subprocess.CompletedProcess) -> None:
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("P2P_NODE_OLLAMA_URL=http://ollama-guard:11434", self.env_file())
        self.assertIn("Ollama host", r.stdout)

    def assert_bundled(self, r: subprocess.CompletedProcess) -> None:
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("P2P_NODE_OLLAMA_URL=http://ollama:11434", self.env_file())
        self.assertIn("Ollama bundled", r.stdout)

    # ---- auto -----------------------------------------------------------------------------------
    def test_desktop_loopback_ollama_is_used_even_with_nvidia(self) -> None:
        r = self.run_setup(ollama="http://127.0.0.1:11434", nvidia="1")
        self.assert_host(r)
        self.assertIn("answers on this host", r.stdout)
        self.assertNotIn("compose.nvidia.yml", self.env_file())
        self.assertIn("nvidia:Test GPU:24", self.env_file())  # the GPU claim is still filled

    def test_linux_bridge_ollama_is_used(self) -> None:
        r = self.run_setup(engine="Ubuntu 24.04", ollama="http://172.17.0.1:11434")
        self.assert_host(r)

    def test_linux_loopback_only_falls_back_with_hint(self) -> None:
        r = self.run_setup(engine="Ubuntu 24.04", ollama="http://127.0.0.1:11434")
        self.assert_bundled(r)
        self.assertIn("OLLAMA_HOST=172.17.0.1:11434", r.stdout)
        self.assertIn("never 0.0.0.0", r.stdout)

    def test_linux_public_bridge_answer_is_ignored(self) -> None:
        # SECURITY: a non-private address from the engine is never probed or used (CWE-918).
        r = self.run_setup(engine="Ubuntu 24.04", bridge="8.8.8.8", ollama="http://8.8.8.8:11434")
        self.assert_bundled(r)

    def test_no_host_ollama_bundled_with_nvidia_overlay(self) -> None:
        r = self.run_setup(nvidia="1")
        self.assert_bundled(r)
        self.assertIn("(nvidia)", r.stdout)

    # ---- explicit choices -----------------------------------------------------------------------
    def test_bundled_wins_over_host(self) -> None:
        r = self.run_setup("--ollama", "bundled", ollama="http://127.0.0.1:11434")
        self.assert_bundled(r)

    def test_host_ollama_alias(self) -> None:
        r = self.run_setup("--host-ollama", ollama="http://127.0.0.1:11434")
        self.assert_host(r)

    def test_host_without_answer_warns(self) -> None:
        r = self.run_setup("--ollama", "host")
        self.assert_host(r)
        self.assertIn("no Ollama answered", r.stdout)

    def test_bad_value_refused(self) -> None:
        r = self.run_setup("--ollama", "remote")
        self.assertEqual(r.returncode, 2)
        self.assertIn("--ollama: auto, host or bundled", r.stderr)

    def test_mock_with_ollama_refused(self) -> None:
        r = self.run_setup("--mock-ollama", "--ollama", "host")
        self.assertEqual(r.returncode, 1)

    # ---- warnings -------------------------------------------------------------------------------
    def test_missing_model_warns(self) -> None:
        r = self.run_setup("--models", "llama3.2:1b,qwen2.5", ollama="http://127.0.0.1:11434")
        self.assert_host(r)
        self.assertIn("does not have: qwen2.5:latest", r.stdout)
        self.assertNotIn("llama3.2:1b.", r.stdout)

    def test_old_version_warns(self) -> None:
        r = self.run_setup(ollama="http://127.0.0.1:11434", version="0.39.2")
        self.assert_host(r)
        self.assertIn("the host Ollama is 0.39.2", r.stdout)

    def test_all_addresses_warns(self) -> None:
        r = self.run_setup(ollama="http://127.0.0.1:11434", listen="0.0.0.0")
        self.assert_host(r)
        self.assertIn("listens on all addresses", r.stdout)

    def test_loopback_listen_no_warning(self) -> None:
        r = self.run_setup(ollama="http://127.0.0.1:11434")
        self.assert_host(r)
        self.assertNotIn("WARNING", r.stdout)


if __name__ == "__main__":
    unittest.main(verbosity=2)
