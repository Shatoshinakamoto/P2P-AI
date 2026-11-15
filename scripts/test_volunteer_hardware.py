#!/usr/bin/env python3
"""Tests for deploy/volunteer/setup.sh --hardware and --apply-ollama-settings (the hardware profile, 2026-11-15).

Purpose: run the real setup.sh, in a throw-away copy of deploy/volunteer, with stub programs (docker, curl, nvidia-smi,
and for the Windows cases uname, cygpath and powershell.exe) and --no-start, and check what it writes:
  * auto picks cpu, gpu-small or gpu-large from the GPU memory the chosen Ollama can use, and the .env carries the
    profile's model, context per task, answer slots, flash attention and KV cache type (bundled Ollama) or only the
    context per task for ollama-guard (host Ollama);
  * --models wins over the profile's model; the embedding model and the context pool come only with the own gateway;
  * unified-128 falls back to qwen3-coder:30b when memory is short;
  * refusals: an unknown profile, --hardware or --apply-ollama-settings with --role gateway, --apply-ollama-settings
    with the bundled Ollama;
  * --apply-ollama-settings on Windows (stub PowerShell): the old values are saved first, the three settings are set,
    Ollama is restarted only when no model is loaded, and a later run without the flag puts the old values back and
    removes the saved file. On Linux nothing is changed and the systemd drop-in is printed.
Trust boundaries exercised: operator options (CWE-20); the host Ollama's settings change only on the explicit flag
(NIST CM-7); restored values are only the three known names with checked values (CWE-20).
Security: setup runs in a temporary folder with stubs; nothing on this machine's Ollama or environment is touched.
Run: python3 -I scripts/test_volunteer_hardware.py   (standard library only)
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

DOCKER = r"""#!/bin/sh
case "$*" in
  "compose version --short") echo "2.29.1" ;;
  "info --format {{.OperatingSystem}}") echo "Docker Desktop" ;;
  "version --format {{.Server.Os}} {{.Server.Version}}") echo "linux 27.3.1" ;;
esac
case "$*" in
  *gencert*)
    for a in "$@"; do case "$a" in type=bind,source=*) src="${a#type=bind,source=}"; src="${src%%,target=*}" ;; esac; done
    mkdir -p "$src/ca" "$src/server" && : > "$src/ca/ca.pem" && : > "$src/server/tls.crt" && : > "$src/server/tls.key" ;;
esac
exit 0
"""
# FAKE_OLLAMA: base URL that answers; FAKE_TAGS: models it has; FAKE_PS: models loaded right now.
CURL = r"""#!/bin/sh
for a in "$@"; do url="$a"; done
echo "curl $url" >> "$STUBLOG"
for base in ${FAKE_OLLAMA}; do
  case "$url" in
    "$base/api/version") printf '{"version":"0.40.16"}'; exit 0 ;;
    "$base/api/tags") printf '{"models":[%s]}' "${FAKE_TAGS}"; exit 0 ;;
    "$base/api/ps") printf '{"models":[%s]}' "${FAKE_PS}"; exit 0 ;;
  esac
done
exit 7
"""
NVIDIA = r"""#!/bin/sh
[ -n "${FAKE_VRAM_MIB}" ] || exit 9
case "$*" in
  "-L") echo "GPU 0: Test GPU" ;;
  *memory.total*nounits*) case "$*" in *name*) echo "Test GPU, ${FAKE_VRAM_MIB}" ;; *) echo "${FAKE_VRAM_MIB}" ;; esac ;;
esac
"""
UNAME = r"""#!/bin/sh
case "$1" in -s) echo "${FAKE_UNAME:-Linux}" ;; -m) echo "x86_64" ;; *) echo "${FAKE_UNAME:-Linux}" ;; esac
"""
CYGPATH = "#!/bin/sh\nshift; printf '%s' \"$1\"\n"
# Stub powershell.exe: keeps "User" environment variables in $ENVSTORE (NAME=VALUE lines) and logs every command.
POWERSHELL = r"""#!/bin/bash
cmd="${@: -1}"
echo "ps $cmd" >> "$STUBLOG"
case "$cmd" in
  *Stop-Process*) echo "restarted" >> "$STUBLOG" ;;   # first: the restart also reads the environment again
  *GetEnvironmentVariable*)
    n="$(printf '%s' "$cmd" | sed -n "s/.*GetEnvironmentVariable('\([A-Z_]*\)'.*/\1/p")"
    grep "^$n=" "$ENVSTORE" 2>/dev/null | head -n1 | cut -d= -f2- ;;
  *SetEnvironmentVariable*)
    n="$(printf '%s' "$cmd" | sed -n "s/.*SetEnvironmentVariable('\([A-Z_]*\)'.*/\1/p")"
    v="$(printf '%s' "$cmd" | sed -n "s/.*SetEnvironmentVariable('[A-Z_]*','\([^']*\)'.*/\1/p")"
    grep -v "^$n=" "$ENVSTORE" > "$ENVSTORE.tmp" 2>/dev/null; mv "$ENVSTORE.tmp" "$ENVSTORE"
    [ -n "$v" ] && echo "$n=$v" >> "$ENVSTORE" ;;
  *qwMemorySize*) echo "${FAKE_WIN_VRAM:-0}" ;;
  *TotalPhysicalMemory*) echo "${FAKE_WIN_RAM:-32}" ;;
  *"ollama app.exe"*Test-Path*) echo 'C:/Users/u/AppData/Local/Programs/Ollama/ollama app.exe' ;;
esac
exit 0
"""


# Stub netstat (Windows' format): prints $FAKE_NETSTAT for the IPv4 table and nothing for IPv6.
NETSTAT = r"""#!/bin/bash
case "$*" in *TCPv6*) exit 0 ;; esac
printf '%b' "${FAKE_NETSTAT:-}"
"""


class Hardware(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="volunteer-hw-"))
        self.dir = self.tmp / "deploy" / "volunteer"
        shutil.copytree(SETUP_DIR, self.dir, ignore=shutil.ignore_patterns(".env", "secrets", "gateway", "tls", "*.saved"))
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        self.log = self.tmp / "stub.log"
        self.log.write_text("")
        self.store = self.tmp / "userenv"
        self.store.write_text("OLLAMA_NUM_PARALLEL=4\n")  # the volunteer's own value before setup
        self.token = self.tmp / "token"
        self.token.write_text(secrets.token_hex(24))
        self.token.chmod(0o600)

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp, ignore_errors=True)

    def stub(self, name: str, body: str) -> None:
        f = self.bin / name
        f.write_text(body)
        f.chmod(f.stat().st_mode | stat.S_IXUSR)

    def run_setup(self, *args: str, windows: bool = False, **fake: str) -> subprocess.CompletedProcess:
        for name, body in (("docker", DOCKER), ("curl", CURL), ("nvidia-smi", NVIDIA)):
            self.stub(name, body)
        if windows:
            self.stub("uname", UNAME)
            self.stub("cygpath", CYGPATH)
            self.stub("powershell.exe", POWERSHELL)
            self.stub("netstat", NETSTAT)
        env = {"PATH": f"{self.bin}:{os.environ.get('PATH', '/usr/bin:/bin')}", "HOME": str(self.tmp),
               "STUBLOG": str(self.log), "ENVSTORE": str(self.store),
               "FAKE_UNAME": "MINGW64_NT-10.0" if windows else "Linux"}
        env.update({k.upper(): v for k, v in fake.items()})
        cmd = ["bash", str(self.dir / "setup.sh"), "--no-start", "--no-build", "--no-probe", "--linux", "off", *args]
        return subprocess.run(cmd, env=env, capture_output=True, text=True, timeout=60, cwd=self.tmp)

    def remote(self) -> list:
        return ["--gateway-url", "https://gw.example.org:8090", "--gateway-id", "gw1", "--pubkey", "a" * 64,
                "--token-file", str(self.token)]

    def settings(self) -> dict:
        out = {}
        for line in (self.dir / ".env").read_text().splitlines():
            if "=" in line and not line.startswith("#"):
                k, v = line.split("=", 1)
                out[k] = v
        return out

    def ok(self, r: subprocess.CompletedProcess) -> None:
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)

    # ---- auto and the values ----------------------------------------------------------------------------------
    def test_auto_cpu_with_bundled_ollama(self) -> None:
        r = self.run_setup(*self.remote(), "--ollama", "bundled")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_HARDWARE_PROFILE"], "cpu")
        self.assertEqual(s["P2P_NODE_MODELS"], "qwen2.5-coder:7b")
        self.assertEqual((s["P2P_OLLAMA_CONTEXT_LENGTH"], s["P2P_OLLAMA_NUM_PARALLEL"]), ("8192", "2"))
        self.assertEqual((s["P2P_OLLAMA_FLASH_ATTENTION"], s["P2P_OLLAMA_KV_CACHE_TYPE"]), ("", ""))
        self.assertEqual(s["P2P_HOST_OLLAMA_NUM_CTX"], "")

    def test_auto_gpu_small_and_large_with_nvidia(self) -> None:
        for mib, profile in (("12288", "gpu-small"), ("24576", "gpu-large"), ("4096", "cpu")):
            with self.subTest(mib=mib):
                self.ok(self.run_setup("--force", *self.remote(), "--ollama", "bundled", fake_vram_mib=mib))
                s = self.settings()
                self.assertEqual(s["P2P_HARDWARE_PROFILE"], profile)
                if profile != "cpu":
                    self.assertEqual((s["P2P_OLLAMA_CONTEXT_LENGTH"], s["P2P_OLLAMA_FLASH_ATTENTION"],
                                      s["P2P_OLLAMA_KV_CACHE_TYPE"]), ("16384", "1", "q8_0"))

    def test_host_ollama_gets_context_through_the_guard_only(self) -> None:
        r = self.run_setup(*self.remote(), "--hardware", "gpu-large", fake_ollama="http://127.0.0.1:11434",
                           fake_tags='{"name":"qwen2.5-coder:7b"}')
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_HOST_OLLAMA_NUM_CTX"], "16384")
        self.assertEqual(s["P2P_OLLAMA_NUM_PARALLEL"], "")  # the volunteer's own Ollama is not changed
        self.assertIn("OLLAMA_NUM_PARALLEL=2 OLLAMA_FLASH_ATTENTION=1 OLLAMA_KV_CACHE_TYPE=q8_0", r.stdout)
        self.assertEqual(s["P2P_NODE_MODELS"], "qwen2.5-coder:7b")  # remote gateway: no embedding model

    def test_own_gateway_gets_embedding_model_and_context_pool(self) -> None:
        r = self.run_setup("--ollama", "bundled", "--hardware", "gpu-large")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_NODE_MODELS"], "qwen2.5-coder:7b,embeddinggemma:latest")
        self.assertEqual((s["GATEWAY_CONTEXT_POOL"], s["P2P_EMBED_MODEL"]), ("true", "embeddinggemma:latest"))
        self.assertEqual(s["GATEWAY_CONTEXT_POOL_SIZE"], "standard")
        r = self.run_setup("--force", "--ollama", "bundled", "--hardware", "cpu")
        self.ok(r)
        self.assertEqual((self.settings()["GATEWAY_CONTEXT_POOL"], self.settings()["P2P_EMBED_MODEL"]), ("false", ""))

    def test_models_option_wins(self) -> None:
        self.ok(self.run_setup(*self.remote(), "--ollama", "bundled", "--hardware", "gpu-large", "--models", "llama3.2:1b"))
        self.assertEqual(self.settings()["P2P_NODE_MODELS"], "llama3.2:1b")

    def test_unified_profile_sets_large_code_search_with_own_gateway(self) -> None:
        # Pheonix, 2026-11-15: the larger code search limits (100 to 500 MB repositories) only on unified profiles.
        self.ok(self.run_setup("--ollama", "bundled", "--hardware", "unified-64"))
        s = self.settings()
        self.assertEqual((s["GATEWAY_CONTEXT_POOL"], s["GATEWAY_CONTEXT_POOL_SIZE"]), ("true", "large"))
        self.assertEqual(s["P2P_NODE_MODELS"], "qwen3-coder:30b,embeddinggemma:latest")

    def test_untagged_model_names_get_latest(self) -> None:
        # PC run rs4: names are compared exactly, and Ollama lists an untagged model as name:latest.
        self.ok(self.run_setup(*self.remote(), "--ollama", "bundled", "--models", "llama3.2,llama3.2:latest,qwen2.5-coder:7b"))
        self.assertEqual(self.settings()["P2P_NODE_MODELS"], "llama3.2:latest,qwen2.5-coder:7b")

    def test_unified_128_falls_back_when_memory_is_short(self) -> None:
        # This test machine has less than 128 GB, so the large model is replaced by the fallback.
        r = self.run_setup(*self.remote(), "--ollama", "bundled", "--hardware", "unified-128")
        self.ok(r)
        self.assertEqual(self.settings()["P2P_NODE_MODELS"], "qwen3-coder:30b")
        self.assertIn("using qwen3-coder:30b", r.stdout)
        self.assertIn("experimental", r.stdout)

    # ---- refusals ---------------------------------------------------------------------------------------------
    def assert_refused(self, code: int, *args: str) -> None:
        r = self.run_setup(*args)
        self.assertEqual(r.returncode, code, r.stdout + r.stderr)
        self.assertFalse((self.dir / ".env").exists())

    def test_refusals(self) -> None:
        self.assert_refused(2, *self.remote(), "--hardware", "huge")
        self.assert_refused(1, "--role", "gateway", "--public-host", "gw.example.org", "--hardware", "cpu")
        self.assert_refused(1, "--role", "gateway", "--public-host", "gw.example.org", "--apply-ollama-settings")
        self.assert_refused(1, *self.remote(), "--ollama", "bundled", "--apply-ollama-settings")

    # ---- applying to the volunteer's own Ollama ---------------------------------------------------------------
    def test_apply_on_windows_saves_sets_and_restores(self) -> None:
        host = {"fake_ollama": "http://127.0.0.1:11434", "fake_tags": '{"name":"qwen2.5-coder:7b"}', "fake_ps": "",
                "fake_win_vram": "20"}
        r = self.run_setup(*self.remote(), "--apply-ollama-settings", windows=True, **host)
        self.ok(r)
        self.assertEqual(self.settings()["P2P_HARDWARE_PROFILE"], "gpu-large")  # 20 GB from the registry query
        env = dict(l.split("=", 1) for l in self.store.read_text().split())
        self.assertEqual(env, {"OLLAMA_NUM_PARALLEL": "2", "OLLAMA_FLASH_ATTENTION": "1", "OLLAMA_KV_CACHE_TYPE": "q8_0"})
        saved = (self.dir / "host-ollama-settings.saved").read_text()
        self.assertIn("OLLAMA_NUM_PARALLEL=4", saved)  # the volunteer's own value
        self.assertIn("restarted", self.log.read_text())
        # The restart reads the OLLAMA_* values again from the machine and user settings before it starts Ollama,
        # because a started program inherits the old environment (PC run rs3, 2026-11-15).
        restart = next(l for l in self.log.read_text().splitlines() if "Stop-Process" in l)
        self.assertLess(restart.index("GetEnvironmentVariables($s)"), restart.index("Start-Process"))
        self.assertIn('"Machine","User"', restart)
        self.assertIn('Remove-Item -LiteralPath ("Env:" + $n)', restart)
        # A second apply keeps the first saved values (it never saves the profile's values as "old").
        self.ok(self.run_setup("--force", *self.remote(), "--apply-ollama-settings", windows=True, **host))
        self.assertIn("OLLAMA_NUM_PARALLEL=4", (self.dir / "host-ollama-settings.saved").read_text())
        # Unticked: the old values come back and the saved file is removed.
        r = self.run_setup("--force", *self.remote(), windows=True, **host)
        self.ok(r)
        self.assertEqual(self.store.read_text().split(), ["OLLAMA_NUM_PARALLEL=4"])
        self.assertFalse((self.dir / "host-ollama-settings.saved").exists())
        self.assertIn("put back", r.stdout)

    def test_apply_skips_restart_while_a_model_is_loaded(self) -> None:
        r = self.run_setup(*self.remote(), "--apply-ollama-settings", windows=True, fake_ollama="http://127.0.0.1:11434",
                           fake_tags='{"name":"qwen2.5-coder:7b"}', fake_ps='{"name":"llama3.2:1b"}')
        self.ok(r)
        self.assertIn("was not restarted", r.stdout)
        self.assertNotIn("restarted\n", self.log.read_text())

    def test_windows_warns_when_the_host_ollama_listens_on_all_addresses(self) -> None:
        # PC run rs3 (2026-11-15): ss is missing on Windows, so the warning was skipped; netstat is read instead.
        host = {"fake_ollama": "http://127.0.0.1:11434", "fake_tags": '{"name":"qwen2.5-coder:7b"}'}
        listen_all = "  TCP    0.0.0.0:11434          0.0.0.0:0              LISTENING\\r\\n"
        listen_local = "  TCP    127.0.0.1:11434        0.0.0.0:0              LISTENING\\r\\n" \
                       "  TCP    127.0.0.1:50000        0.0.0.0:11434          ESTABLISHED\\r\\n"
        r = self.run_setup(*self.remote(), windows=True, fake_netstat=listen_all, **host)
        self.ok(r)
        self.assertIn("listens on all addresses", r.stdout)
        r = self.run_setup("--force", *self.remote(), windows=True, fake_netstat=listen_local, **host)
        self.ok(r)
        self.assertNotIn("listens on all addresses", r.stdout)

    def test_apply_on_linux_changes_nothing_and_prints_the_drop_in(self) -> None:
        # Docker Desktop on Linux reaches the host Ollama on 127.0.0.1 (the stub engine says Docker Desktop).
        r = self.run_setup(*self.remote(), "--apply-ollama-settings", fake_ollama="http://127.0.0.1:11434",
                           fake_tags='{"name":"qwen2.5-coder:7b"}')
        self.ok(r)
        self.assertIn("sudo systemctl edit ollama", r.stdout)
        self.assertEqual(self.store.read_text(), "OLLAMA_NUM_PARALLEL=4\n")
        self.assertFalse((self.dir / "host-ollama-settings.saved").exists())


if __name__ == "__main__":
    unittest.main(verbosity=2)
