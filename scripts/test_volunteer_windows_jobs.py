#!/usr/bin/env python3
"""Tests for setup.sh --windows-jobs (ADR-037 P2): where a volunteer node runs the gateway's Windows jobs.

Purpose: run the real deploy/volunteer/setup.sh in a throw-away copy with stub `docker`, `curl`, `nvidia-smi` and,
for the Windows cases, stub `uname` (MINGW64) and `cygpath` programs (no Docker daemon, no network, no Windows) and
--no-start, and check what it writes and refuses:
  * default vm: no host-runner overlay, P2P_WINDOWS_JOBS=vm, no runner port;
  * codex-elevated on "Windows" with Docker: compose.windows-host.yml in COMPOSE_FILE (plus
    compose.windows-host-remote.yml for a remote gateway), P2P_WINDOWS_JOBS and P2P_WINDOWS_HOST_RUNNER_PORT=7400,
    and the "setup: windows-jobs: missing|ready" line the desktop app reads;
  * refusals (fail closed): an unknown value, codex-restricted and appcontainer (no runner serves them here),
    codex-elevated on Linux, with Podman, with --windows / --windows-auto, and for --role gateway.
Trust boundaries exercised: operator options (CWE-20, CWE-88); NIST AC-6 (codex-restricted never for gateway work).
Security: the stubs print fixed values; no key is made. The token file holds a random test value.
Run: python3 -I scripts/test_volunteer_windows_jobs.py   (standard library only)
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
FAKE_ID = "0123456789abcdef0123456789abcdef01234567"

# A container engine stub: answers the version and info questions setup asks, fakes the certificate and key steps.
ENGINE = r"""#!/bin/sh
echo "$0 $*" >> "$STUBLOG"
case "$*" in
  "compose version --short") echo "2.29.1"; exit 0 ;;
  "info --format {{.OperatingSystem}}") echo "Docker Desktop"; exit 0 ;;
esac
case "$*" in
  *gencert*)
    for a in "$@"; do case "$a" in type=bind,source=*) src="${a#type=bind,source=}"; src="${src%%,target=*}" ;; esac; done
    mkdir -p "$src/ca" "$src/server" && : > "$src/ca/ca.pem" && : > "$src/server/tls.crt" && : > "$src/server/tls.key" ;;
  *keygen*) echo "FAKEID"; echo "FAKEID.reach.p2p-ai.invalid" ;;
esac
exit 0
""".replace("FAKEID", FAKE_ID)
CURL = "#!/bin/sh\nexit 7\n"
NVIDIA = "#!/bin/sh\nexit 9\n"
# Git Bash on Windows: uname -s says MINGW64_NT-...; every other uname question goes to the real program.
UNAME = "#!/bin/sh\nif [ \"$1\" = -s ]; then echo MINGW64_NT-10.0-26100; else exec /usr/bin/uname \"$@\"; fi\n"
# cygpath -m PATH: the stub keeps the path as it is (the tests never reach Docker).
CYGPATH = "#!/bin/sh\nprintf '%s' \"$2\"\n"


class WindowsJobs(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="volunteer-winjobs-"))
        self.dir = self.tmp / "deploy" / "volunteer"
        shutil.copytree(SETUP_DIR, self.dir, ignore=shutil.ignore_patterns(".env", "secrets", "gateway", "tls"))
        shutil.copy(ROOT / "deploy" / "Dockerfile.egress", self.tmp / "deploy" / "Dockerfile.egress")
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        self.winbin = self.tmp / "winbin"
        self.winbin.mkdir()
        for d, name, body in ((self.bin, "docker", ENGINE), (self.bin, "podman", ENGINE), (self.bin, "curl", CURL),
                              (self.bin, "nvidia-smi", NVIDIA), (self.winbin, "uname", UNAME),
                              (self.winbin, "cygpath", CYGPATH)):
            f = d / name
            f.write_text(body)
            f.chmod(f.stat().st_mode | stat.S_IXUSR)
        self.log = self.tmp / "stub.log"
        self.log.write_text("")
        self.token = self.tmp / "token"
        self.token.write_text(secrets.token_hex(24))
        self.token.chmod(0o600)

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp, ignore_errors=True)

    def run_setup(self, *args: str, windows: bool = False, engine: str = "") -> subprocess.CompletedProcess:
        path = f"{self.bin}:{os.environ.get('PATH', '/usr/bin:/bin')}"
        if windows:
            path = f"{self.winbin}:{path}"
        env = {"PATH": path, "HOME": str(self.tmp), "STUBLOG": str(self.log)}
        if engine:
            env["P2P_CONTAINER_ENGINE"] = engine
        cmd = ["bash", str(self.dir / "setup.sh"), "--no-start", "--no-build", "--no-probe", *args]
        return subprocess.run(cmd, env=env, capture_output=True, text=True, timeout=60, cwd=self.dir)

    def settings(self) -> dict:
        out = {}
        for line in (self.dir / ".env").read_text().splitlines():
            if "=" in line and not line.startswith("#"):
                k, v = line.split("=", 1)
                out[k] = v
        return out

    def ok(self, r: subprocess.CompletedProcess) -> None:
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)

    def refused(self, r: subprocess.CompletedProcess, code: int, text: str) -> None:
        self.assertEqual(r.returncode, code, r.stdout + r.stderr)
        self.assertIn(text, r.stderr)

    def node_args(self) -> list:
        return ["--gateway-url", "https://gw.example.org:8090", "--gateway-id", "gw1", "--pubkey", "a" * 64,
                "--token-file", str(self.token), "--ollama", "bundled"]

    # ---- default -------------------------------------------------------------------------------------------------
    def test_default_is_vm_and_adds_nothing(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_WINDOWS_JOBS"], "vm")
        self.assertNotIn("compose.windows-host.yml", s["COMPOSE_FILE"])
        self.assertNotIn("P2P_WINDOWS_HOST_RUNNER_PORT", s)
        self.assertNotIn("windows-jobs:", r.stdout)

    # ---- codex-elevated ------------------------------------------------------------------------------------------
    def test_codex_elevated_local_gateway(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled", "--windows-jobs", "codex-elevated",
                           windows=True, engine="docker")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_WINDOWS_JOBS"], "codex-elevated")
        self.assertEqual(s["P2P_WINDOWS_HOST_RUNNER_PORT"], "7400")
        files = s["COMPOSE_FILE"].split(":")
        self.assertIn("compose.windows-host.yml", files)
        self.assertNotIn("compose.windows-host-remote.yml", files)
        # The own gateway accepts the Codex runner's isolation host-os (found in the PC click-through).
        self.assertIn("compose.windows-host-local.yml", files)
        # --dev-tools was not given, so exec stays off; with it, admin keys get exec on the Windows runner.
        self.assertEqual(s["GATEWAY_EXEC"], "off")
        # No programs in winbox-bin yet: the app is told, and setup still finishes (the runner starts later).
        self.assertIn("setup: windows-jobs: missing", r.stdout)

    def test_codex_elevated_remote_gateway_and_programs_found(self) -> None:
        winbox = self.dir / "winbox-bin"
        winbox.mkdir()
        (winbox / "p2psandbox.exe").write_bytes(b"MZ")
        (winbox / "p2p-winbox-codex.exe").write_bytes(b"MZ")
        r = self.run_setup("--role", "node", *self.node_args(), "--windows-jobs", "codex-elevated",
                           windows=True, engine="docker")
        self.ok(r)
        files = self.settings()["COMPOSE_FILE"].split(":")
        self.assertIn("compose.windows-host.yml", files)
        self.assertIn("compose.windows-host-remote.yml", files)
        # A remote gateway's operator decides about host runners; this setup does not touch it.
        self.assertNotIn("compose.windows-host-local.yml", files)
        self.assertIn("setup: windows-jobs: ready", r.stdout)

    def test_codex_elevated_with_dev_tools_turns_exec_on(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled", "--linux", "off", "--dev-tools",
                           "--windows-jobs", "codex-elevated", windows=True, engine="docker")
        self.ok(r)
        self.assertEqual(self.settings()["GATEWAY_EXEC"], "admin")

    # ---- refusals ------------------------------------------------------------------------------------------------
    def test_unknown_and_unserved_backends_refused(self) -> None:
        # SECURITY: codex-restricted does not limit reads or network and must never run gateway work (ADR-036);
        # appcontainer has no runner in the container stack. Both are refused, not mapped to something else.
        for bad in ("codex-restricted", "appcontainer", "host", "", "vm;id"):
            r = self.run_setup("--role", "both", "--ollama", "bundled", "--windows-jobs", bad,
                               windows=True, engine="docker")
            self.refused(r, 2, "--windows-jobs: vm or codex-elevated")

    def test_codex_elevated_needs_windows(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled", "--windows-jobs", "codex-elevated",
                           engine="docker")
        self.refused(r, 2, "needs Windows with Docker Desktop")

    def test_codex_elevated_refuses_podman(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled", "--windows-jobs", "codex-elevated",
                           windows=True, engine="podman")
        self.refused(r, 2, "Podman cannot reach the runner")

    def test_codex_elevated_refuses_the_vm(self) -> None:
        for vm in ("--windows", "--windows-auto"):
            r = self.run_setup("--role", "both", "--ollama", "bundled", "--windows-jobs", "codex-elevated", vm,
                               windows=True, engine="docker")
            self.refused(r, 1, "leave out --windows and --windows-auto")

    def test_gateway_role_refuses_windows_jobs(self) -> None:
        r = self.run_setup("--role", "gateway", "--public-host", "gw.example.org", "--windows-jobs", "codex-elevated",
                           windows=True, engine="docker")
        self.refused(r, 1, "--role gateway runs no node")


if __name__ == "__main__":
    unittest.main()
