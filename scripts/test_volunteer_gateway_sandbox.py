#!/usr/bin/env python3
"""Tests for setup.sh --node-role, --gateway-sandbox and --tool-host (ADR-037 P3a, EXPERIMENTAL).

Purpose: run the real deploy/volunteer/setup.sh in a throw-away copy with stub `docker`, `curl` and `nvidia-smi`
programs (no Docker daemon, no network) and --no-start, and check what it writes and refuses:
  * defaults: P2P_NODE_ROLE=both, GATEWAY_TOOL_HOST=any, no gateway sandbox overlay, no local tool peers;
  * --gateway-sandbox local (P3b): the runner overlay plus compose.gateway-sandbox-local.yml, no key step (the
    gateway makes its built-in node's key and lists it itself), no tools volume;
  * --gateway-sandbox tools-node: compose.gateway-sandbox.yml and compose.gateway-sandbox-node.yml in COMPOSE_FILE, profile gateway-sandbox, a key volume
    name p2p-gateway-tools-<8 hex> kept across --force, and the peer id printed by `p2pnode --keygen` (the stub's
    FAKE_ID) in GATEWAY_LOCAL_TOOL_PEERS; --tool-host gateway and tools-node are written as given;
  * --node-role models turns the Linux sandbox off; --node-role tools picks no Ollama;
  * refusals (fail closed): unknown values, contradictions (models with tools, tools with Ollama or without a work
    environment), --tool-host gateway without the tools node, and both gateway options with a remote gateway.
Trust boundaries exercised: operator options (CWE-20, CWE-88); NIST AC-6 (tools only where the operator allows).
Security: the stubs print fixed values; no real key is made. The token file holds a random test value.
Run: python3 -I scripts/test_volunteer_gateway_sandbox.py   (standard library only)
"""
import os
import re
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

# A container engine stub: answers the version questions setup asks, fakes the certificate step, and answers any
# keygen command (the relay's and p2pnode --keygen) with a fixed id, as the real programs print it first.
ENGINE = r"""#!/bin/sh
echo "$0 $*" >> "$STUBLOG"
case "$*" in
  "compose version --short") echo "2.29.1"; exit 0 ;;
  "info --format {{.OperatingSystem}}") echo "Docker Engine"; exit 0 ;;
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


class GatewaySandbox(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="volunteer-gwsandbox-"))
        self.dir = self.tmp / "deploy" / "volunteer"
        shutil.copytree(SETUP_DIR, self.dir, ignore=shutil.ignore_patterns(".env", "secrets", "gateway", "tls"))
        shutil.copy(ROOT / "deploy" / "Dockerfile.egress", self.tmp / "deploy" / "Dockerfile.egress")
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        for name, body in (("docker", ENGINE), ("podman", ENGINE), ("curl", CURL), ("nvidia-smi", NVIDIA)):
            f = self.bin / name
            f.write_text(body)
            f.chmod(f.stat().st_mode | stat.S_IXUSR)
        self.log = self.tmp / "stub.log"
        self.log.write_text("")
        self.token = self.tmp / "token"
        self.token.write_text(secrets.token_hex(24))
        self.token.chmod(0o600)

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp, ignore_errors=True)

    def run_setup(self, *args: str) -> subprocess.CompletedProcess:
        env = {"PATH": f"{self.bin}:{os.environ.get('PATH', '/usr/bin:/bin')}", "HOME": str(self.tmp),
               "STUBLOG": str(self.log), "P2P_CONTAINER_ENGINE": "docker"}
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

    def gateway(self, *more: str) -> subprocess.CompletedProcess:
        return self.run_setup("--role", "gateway", "--public-host", "gw.example.org", *more)

    def node_args(self) -> list:
        return ["--gateway-url", "https://gw.example.org:8090", "--gateway-id", "gw1", "--pubkey", "a" * 64,
                "--token-file", str(self.token)]

    # ---- defaults ------------------------------------------------------------------------------------------------
    def test_defaults_change_nothing(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_NODE_ROLE"], "both")
        self.assertEqual(s["GATEWAY_TOOL_HOST"], "any")
        self.assertEqual(s["GATEWAY_LOCAL_TOOL_PEERS"], "")
        self.assertNotIn("compose.gateway-sandbox.yml", s["COMPOSE_FILE"])
        self.assertNotIn("gateway-sandbox", s["COMPOSE_PROFILES"].split(","))
        self.assertNotIn("P2P_GATEWAY_TOOLS_VOLUME", s)
        self.assertNotIn("--keygen /data/node-go.key", self.log.read_text())

    # ---- the gateway's own tools node ----------------------------------------------------------------------------
    def test_gateway_only_with_tools_node(self) -> None:
        r = self.gateway("--gateway-sandbox", "tools-node", "--tool-host", "gateway")
        self.ok(r)
        s = self.settings()
        files = s["COMPOSE_FILE"].split(":")
        self.assertIn("compose.gateway-sandbox.yml", files)
        self.assertIn("compose.gateway-sandbox-node.yml", files)
        self.assertNotIn("compose.gateway-sandbox-local.yml", files)
        self.assertIn("gateway-sandbox", s["COMPOSE_PROFILES"].split(","))
        self.assertEqual(s["P2P_GATEWAY_SANDBOX"], "tools-node")
        self.assertRegex(s["P2P_GATEWAY_TOOLS_VOLUME"], r"^p2p-gateway-tools-[0-9a-f]{8}$")
        # The gateway knows its own tools node by the peer id p2pnode --keygen printed.
        self.assertEqual(s["GATEWAY_LOCAL_TOOL_PEERS"], FAKE_ID)
        self.assertEqual(s["GATEWAY_TOOL_HOST"], "gateway")
        # SECURITY: the key is made with no network, no capabilities and a read-only root, in its own volume.
        log = self.log.read_text()
        keygen = [ln for ln in log.splitlines() if "--keygen /data/node-go.key" in ln]
        self.assertEqual(len(keygen), 1, log)
        for flag in ("--network none", "--read-only", "--cap-drop ALL", "--security-opt no-new-privileges",
                     f"source={s['P2P_GATEWAY_TOOLS_VOLUME']},target=/data"):
            self.assertIn(flag, keygen[0])

    def test_gateway_only_with_built_in_sandbox(self) -> None:
        r = self.gateway("--gateway-sandbox", "local", "--tool-host", "gateway")
        self.ok(r)
        s = self.settings()
        files = s["COMPOSE_FILE"].split(":")
        self.assertIn("compose.gateway-sandbox.yml", files)
        self.assertIn("compose.gateway-sandbox-local.yml", files)
        self.assertNotIn("compose.gateway-sandbox-node.yml", files)
        self.assertIn("gateway-sandbox", s["COMPOSE_PROFILES"].split(","))
        self.assertEqual(s["P2P_GATEWAY_SANDBOX"], "local")
        self.assertEqual(s["GATEWAY_TOOL_HOST"], "gateway")
        # The gateway makes its built-in node's key itself and lists its peer id; setup makes no key or volume.
        self.assertEqual(s["GATEWAY_LOCAL_TOOL_PEERS"], "")
        self.assertNotIn("P2P_GATEWAY_TOOLS_VOLUME", s)
        self.assertNotIn("--keygen /data/node-go.key", self.log.read_text())

    def test_tools_node_volume_is_kept_across_force(self) -> None:
        self.ok(self.gateway("--gateway-sandbox", "tools-node"))
        first = self.settings()["P2P_GATEWAY_TOOLS_VOLUME"]
        self.ok(self.gateway("--gateway-sandbox", "tools-node", "--force"))
        self.assertEqual(self.settings()["P2P_GATEWAY_TOOLS_VOLUME"], first)

    def test_both_role_with_tools_node_and_tools_node_host(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled", "--gateway-sandbox", "tools-node",
                           "--tool-host", "tools-node")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["GATEWAY_TOOL_HOST"], "tools-node")
        self.assertEqual(s["GATEWAY_LOCAL_TOOL_PEERS"], FAKE_ID)
        self.assertEqual(s["P2P_NODE_ROLE"], "both")

    # ---- node roles ----------------------------------------------------------------------------------------------
    def test_models_role_turns_the_sandbox_off(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled", "--node-role", "models")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_NODE_ROLE"], "models")
        self.assertNotIn("linux", s["COMPOSE_PROFILES"].split(","))

    def test_tools_role_picks_no_ollama(self) -> None:
        r = self.run_setup("--role", "node", *self.node_args(), "--node-role", "tools")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_NODE_ROLE"], "tools")
        self.assertIn("linux", s["COMPOSE_PROFILES"].split(","))
        self.assertNotIn("ollama", s["COMPOSE_PROFILES"].split(","))

    # ---- refusals ------------------------------------------------------------------------------------------------
    def test_unknown_values_refused(self) -> None:
        for flag, msg in (("--node-role", "--node-role: both, models or tools"),
                          ("--gateway-sandbox", "--gateway-sandbox: off, tools-node or local"),
                          ("--tool-host", "--tool-host: any, gateway or tools-node")):
            for bad in ("", "all", "tools;id", "TOOLS"):
                r = self.run_setup("--role", "both", "--ollama", "bundled", flag, bad)
                self.refused(r, 2, msg)

    def test_models_role_refuses_tools(self) -> None:
        r = self.run_setup("--role", "both", "--ollama", "bundled", "--node-role", "models", "--linux", "base")
        self.refused(r, 1, "--node-role models runs no tools")
        r = self.run_setup("--role", "both", "--ollama", "bundled", "--node-role", "models", "--universal")
        self.refused(r, 1, "--node-role models runs no tools")

    def test_tools_role_refuses_ollama_and_needs_a_sandbox(self) -> None:
        r = self.run_setup("--role", "node", *self.node_args(), "--node-role", "tools", "--ollama", "bundled")
        self.refused(r, 1, "--node-role tools uses no Ollama")
        r = self.run_setup("--role", "node", *self.node_args(), "--node-role", "tools", "--linux", "off")
        self.refused(r, 1, "--node-role tools needs a work environment")

    def test_gateway_role_refuses_node_role(self) -> None:
        r = self.gateway("--node-role", "tools")
        self.refused(r, 1, "--role gateway runs no node")

    def test_tool_host_gateway_needs_the_tools_node(self) -> None:
        r = self.gateway("--tool-host", "gateway")
        self.refused(r, 1, "--tool-host gateway needs --gateway-sandbox tools-node or local")

    def test_remote_gateway_refuses_gateway_options(self) -> None:
        for more in (("--gateway-sandbox", "tools-node"), ("--gateway-sandbox", "local"), ("--tool-host", "tools-node")):
            r = self.run_setup("--role", "node", *self.node_args(), "--ollama", "bundled", *more)
            self.refused(r, 1, "set up this computer's own gateway")


if __name__ == "__main__":
    unittest.main()
