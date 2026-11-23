#!/usr/bin/env python3
"""Tests for the gateway relay of the separate peer node (deploy/peer-node, 2026-11-12).

Purpose: the peer node's container used to join gateway_egress, an ordinary bridge, so it could open
connections to the volunteer's LAN, router and host (layout comparison, layout A). Now the node is on
internal networks only and its one way out is the gateway relay (p2pegress in mode gateway). These tests
run the real deploy/peer-node/setup.sh with --no-start and render the real Compose files with
`docker compose config` (no daemon needed, nothing is started) to check that:
  1. the Go node joins only backend and relay_internal, the relay is the only container on gateway_egress,
     every internal network has no host address on its bridge, and the node's gateway proxy is the relay;
  2. the relay's one target is the gateway URL's host:port (443 by default), a private address needs
     --gateway-on-lan, and loopback, localhost, link-local and port 0 are refused even with it;
  3. the other node languages get compose.direct-gateway.yml (and the per-OS twin), with a warning, and
     extra OS pairs and the host-Ollama layout keep the relay dependency;
  4. a release archive's digest-pinned P2P_EGRESS_IMAGE reaches .env, an unpinned one is ignored, and a
     start without a build stops before writing anything when the relay image is missing (CWE-494);
  5. setup.ps1 applies the same address rules (PowerShell 7 in the pinned Microsoft container, with a stub
     docker; skipped without Docker or that image).
Security: NIST SC-7, AC-4; CWE-918 (relay targets), CWE-441, CWE-494 (no registry fallback), CWE-20.
Standard library only. Run: python3 -I scripts/test_peer_node_relay.py
"""
import json
import os
import shutil
import stat
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
D = "e" * 64
# The PowerShell 7 image the project already uses for Linux-side PowerShell checks, pinned by digest (CWE-494).
PWSH_IMAGE = ("mcr.microsoft.com/powershell:7.4-ubuntu-22.04"
              "@sha256:62300a213a9293916333df2b014cd3a8f22fb0b0b65f2bb446aaf436bcf8c868")


def have_compose() -> bool:
    """True when the docker CLI with the Compose plugin is installed (config needs no daemon)."""
    try:
        return subprocess.run(["docker", "compose", "version"], capture_output=True, timeout=30).returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


class PeerNode:
    """A throw-away copy of deploy/peer-node laid out like a release archive (<tmp>/deploy/peer-node)."""

    def __init__(self, release_env: str | None = None):
        self.tmp = tempfile.TemporaryDirectory()
        top = Path(self.tmp.name)
        self.dir = top / "deploy" / "peer-node"
        shutil.copytree(ROOT / "deploy/peer-node", self.dir)
        for leftover in (".env", "secrets", "gateway"):
            p = self.dir / leftover
            if p.is_dir():
                shutil.rmtree(p)
            elif p.exists():
                p.unlink()
        (self.dir / "pk").write_text("1".rjust(64, "0"))
        (self.dir / "tok").write_text("tok-test-123456789012")
        if release_env is not None:
            (top / "RELEASE-IMAGES.env").write_text(release_env)

    def setup(self, *args: str, url: str = "https://gw.example.org:8090", start: bool = False,
              path: str | None = None) -> subprocess.CompletedProcess:
        """Run setup.sh with the fixed gateway values plus ARGS; --no-start unless START."""
        cmd = ["bash", "setup.sh", "--gateway-url", url, "--gateway-id", "g1", "--pubkey-file", "pk",
               "--token-file", "tok", "--no-gateway-check", "-y", "--force", *args]
        if not start:
            cmd.append("--no-start")
        env = dict(os.environ)
        env["P2P_ALLOW_DEPRECATED_NODE"] = "1"  # ADR-034: deprecated node languages are still tested here
        if path:
            env["PATH"] = path + os.pathsep + env["PATH"]
        return subprocess.run(cmd, cwd=self.dir, capture_output=True, text=True, env=env, timeout=120)

    def env(self) -> str:
        p = self.dir / ".env"
        return p.read_text() if p.exists() else ""

    def config(self) -> dict:
        """The rendered project (`docker compose config` reads .env, COMPOSE_FILE and COMPOSE_PROFILES)."""
        r = subprocess.run(["docker", "compose", "config", "--format", "json"], cwd=self.dir,
                           capture_output=True, text=True, timeout=120)
        if r.returncode != 0:
            raise AssertionError("docker compose config failed: " + r.stderr[-400:])
        return json.loads(r.stdout)

    def close(self):
        self.tmp.cleanup()


def nets(cfg: dict, svc: str) -> list[str]:
    return sorted((cfg["services"][svc].get("networks") or {}).keys())


@unittest.skipUnless(shutil.which("bash") and have_compose(), "needs bash and docker with the Compose plugin")
class SetupShRelay(unittest.TestCase):
    def setUp(self):
        self.pn = PeerNode()

    def tearDown(self):
        self.pn.close()

    def test_go_node_reaches_only_the_relay(self):
        r = self.pn.setup("--sandbox", "base", "--web", "docs")
        self.assertEqual(r.returncode, 0, r.stderr)
        cfg = self.pn.config()
        self.assertEqual(nets(cfg, "p2p-node"), ["backend", "relay_internal"])
        self.assertEqual(nets(cfg, "gateway-relay"), ["gateway_egress", "relay_internal"])
        on_egress = sorted(s for s in cfg["services"] if "gateway_egress" in nets(cfg, s))
        self.assertEqual(on_egress, ["gateway-relay"], "only the relay may have a way out to the gateway")
        node = cfg["services"]["p2p-node"]
        self.assertEqual(node["environment"]["P2P_NODE_GATEWAY_PROXY"], "http://gateway-relay:3128")
        self.assertEqual(node["environment"]["P2P_NODE_REQUIRE_HTTPS"], "1")
        self.assertIn("gateway-relay", node["depends_on"])
        relay = cfg["services"]["gateway-relay"]
        self.assertEqual(relay["environment"]["P2P_EGRESS_MODE"], "gateway")
        self.assertEqual(relay["environment"]["P2P_EGRESS_GATEWAY_TARGETS"], "gw.example.org:8090")
        self.assertEqual(relay["environment"]["P2P_EGRESS_GATEWAY_ALLOW_PRIVATE"], "0")
        self.assertFalse(relay.get("ports"), "the relay publishes no port")
        self.assertEqual(relay["cap_drop"], ["ALL"])
        self.assertTrue(relay["read_only"])
        self.assertEqual(relay["user"], "10006:10006")
        # SECURITY: internal networks, and no host address on their bridges (NIST SC-7).
        for n in ("backend", "relay_internal", "web_internal"):
            self.assertTrue(cfg["networks"][n].get("internal"), n)
            self.assertEqual(cfg["networks"][n].get("driver_opts", {}).get("com.docker.network.bridge.inhibit_ipv4"),
                             "true", n)
        self.assertFalse(cfg["networks"]["gateway_egress"].get("internal"))

    def test_relay_target_defaults_to_port_443(self):
        r = self.pn.setup(url="https://gw.example.org/")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("P2P_RELAY_TARGETS=gw.example.org:443\n", self.pn.env())
        self.assertIn("P2P_RELAY_ALLOW_PRIVATE=0\n", self.pn.env())

    def test_private_address_needs_gateway_on_lan(self):
        for url in ("https://192.168.1.20:8090", "https://10.0.0.5", "https://172.17.0.1:18090", "https://100.64.1.1"):
            r = self.pn.setup(url=url)
            self.assertEqual(r.returncode, 2, url)
            self.assertIn("--gateway-on-lan", r.stderr)
            self.assertEqual(self.pn.env(), "", "a refused run wrote .env")
        r = self.pn.setup("--gateway-on-lan", url="https://192.168.1.20:8090")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("P2P_RELAY_TARGETS=192.168.1.20:8090\n", self.pn.env())
        self.assertIn("P2P_RELAY_ALLOW_PRIVATE=1\n", self.pn.env())
        self.assertEqual(self.pn.config()["services"]["gateway-relay"]["environment"]
                         ["P2P_EGRESS_GATEWAY_ALLOW_PRIVATE"], "1")

    def test_loopback_and_link_local_are_refused_even_on_lan(self):
        for url in ("https://127.0.0.1:8090", "https://localhost", "https://169.254.169.254", "https://0.0.0.0:8090",
                    "https://gw.example.org:0", "https://gw.example.org:70000"):
            r = self.pn.setup("--gateway-on-lan", url=url)
            self.assertEqual(r.returncode, 2, url)
            self.assertEqual(self.pn.env(), "", url)

    def test_other_languages_get_the_direct_layout_with_a_warning(self):
        r = self.pn.setup("--lang", "python", "--sandbox", "dev-core-debian12,dev-core-ubi9")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("cannot use the gateway relay", r.stderr)
        self.assertIn("compose.direct-gateway.yml:compose.direct-gateway.os.ubi9.yml", self.pn.env())
        cfg = self.pn.config()
        for svc in ("p2p-node", "p2p-node-ubi9"):
            self.assertEqual(nets(cfg, svc), ["backend", "gateway_egress", "relay_internal"], svc)
            # The entrypoint refuses the relay setting for languages other than go, so it must be empty.
            self.assertEqual(cfg["services"][svc]["environment"]["P2P_NODE_GATEWAY_PROXY"], "", svc)

    def test_go_has_no_direct_layout_and_no_warning(self):
        r = self.pn.setup("--sandbox", "dev-core-debian12,dev-core-ubuntu2604")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertNotIn("direct-gateway", self.pn.env())
        self.assertNotIn("cannot use the gateway relay", r.stderr)
        cfg = self.pn.config()
        self.assertEqual(nets(cfg, "p2p-node-ubuntu2604"), ["backend", "relay_internal"])
        self.assertEqual(cfg["services"]["p2p-node-ubuntu2604"]["environment"]["P2P_NODE_GATEWAY_PROXY"],
                         "http://gateway-relay:3128")

    def test_host_ollama_keeps_the_relay_dependency(self):
        # compose.host-ollama*.yml replace depends_on with !override, so they must list the relay themselves.
        r = self.pn.setup("--host-ollama", "--sandbox", "dev-core-debian12,dev-core-ubi9", "--web", "docs")
        self.assertEqual(r.returncode, 0, r.stderr)
        cfg = self.pn.config()
        for svc in ("p2p-node", "p2p-node-ubi9"):
            deps = cfg["services"][svc]["depends_on"]
            self.assertIn("gateway-relay", deps, svc)
            self.assertIn("ollama-guard", deps, svc)
            self.assertNotIn("ollama", deps, svc)
        self.assertIn("web", cfg["services"]["p2p-node"]["depends_on"])


@unittest.skipUnless(shutil.which("bash"), "needs bash")
class SetupShRelayImage(unittest.TestCase):
    """Where the relay image comes from: a release archive, or this host (never a registry by name)."""

    def stub_docker(self, d: Path, inspect_rc: int) -> str:
        """A stub docker: compose/info succeed, `image inspect` exits INSPECT_RC; every call is logged."""
        b = d / "bin"
        b.mkdir()
        (b / "docker").write_text('#!/bin/sh\necho "DOCKER $*" >> "%s/log"\n'
                                  'case "$1" in image) exit %d;; esac\nexit 0\n' % (d, inspect_rc))
        (b / "docker").chmod(0o755 | stat.S_IXUSR)
        return str(b)

    RELEASE = (f"P2P_NODE_IMAGE_GO=ghcr.io/o/p2p-ai-node-go@sha256:{'c' * 64}\n"
               f"P2P_EGRESS_IMAGE=ghcr.io/o/p2p-ai-egress@sha256:{D}\n")

    @unittest.skipUnless(have_compose(), "needs docker with the Compose plugin")
    def test_release_relay_image_reaches_env(self):
        pn = PeerNode(self.RELEASE)
        try:
            r = pn.setup()
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertIn(f"P2P_EGRESS_IMAGE=ghcr.io/o/p2p-ai-egress@sha256:{D}\n", pn.env())
            self.assertEqual(pn.config()["services"]["gateway-relay"]["image"], f"ghcr.io/o/p2p-ai-egress@sha256:{D}")
        finally:
            pn.close()

    @unittest.skipUnless(have_compose(), "needs docker with the Compose plugin")
    def test_unpinned_release_relay_image_is_ignored(self):
        pn = PeerNode("P2P_EGRESS_IMAGE=ghcr.io/o/p2p-ai-egress:latest\n")
        try:
            r = pn.setup()
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertNotIn("latest", pn.env())
            self.assertEqual(pn.config()["services"]["gateway-relay"]["image"], "p2p-ai/egress:dev")
        finally:
            pn.close()

    def test_start_without_build_needs_the_local_relay_image(self):
        with tempfile.TemporaryDirectory() as t:
            pn = PeerNode()
            try:
                r = pn.setup("--no-build", start=True, path=self.stub_docker(Path(t), 1))
                self.assertEqual(r.returncode, 1, r.stderr)
                self.assertIn("p2p-ai/egress:dev", r.stderr)
                self.assertEqual(pn.env(), "", "nothing may be written before the check")
                # Never a pull, never an up: the only image call is the local inspect.
                log = (Path(t) / "log").read_text()
                self.assertNotIn("pull", log)
                self.assertNotIn(" up", log)
            finally:
                pn.close()


def pwsh_ready() -> bool:
    """True when the Docker daemon is up and the pinned PowerShell image is present (never pulled here)."""
    try:
        return subprocess.run(["docker", "image", "inspect", PWSH_IMAGE], capture_output=True,
                              timeout=30).returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


@unittest.skipUnless(pwsh_ready(), "needs Docker and the pinned PowerShell 7 image (" + PWSH_IMAGE + ")")
class SetupPs1Relay(unittest.TestCase):
    """setup.ps1's address rules, run by PowerShell 7 on Linux. The run stops at the first refusal (exit 2).

    A value that passes goes on to the Windows-only folder permissions step (DirectorySecurity), which fails on
    Linux with another error: that is enough to show that the address rules let it through.
    """

    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        d = Path(cls.tmp.name)
        # Laid out like the repository (deploy/peer-node), so setup.ps1 finds its RELEASE-IMAGES.env path.
        pn = d / "deploy" / "peer-node"
        shutil.copytree(ROOT / "deploy/peer-node", pn, ignore=shutil.ignore_patterns(".env", "secrets", "gateway"))
        (pn / "pk").write_text("1".rjust(64, "0"))
        (pn / "tok").write_text("tok-test-123456789012")
        (d / "bin").mkdir()
        (d / "bin" / "docker").write_text("#!/bin/sh\nexit 0\n")
        for p in d.rglob("*"):
            p.chmod(0o755 if p.is_dir() else 0o644)
        d.chmod(0o755)
        (d / "bin" / "docker").chmod(0o755)
        cases = [  # (label, url, extra arguments)
            ("private", "https://192.168.1.20:8090", ""),
            ("private-bridge", "https://172.17.0.1:18090", ""),
            ("loopback-on-lan", "https://127.0.0.1:8090", "-GatewayOnLan"),
            ("localhost-on-lan", "https://localhost", "-GatewayOnLan"),
            ("link-local-on-lan", "https://169.254.169.254", "-GatewayOnLan"),
            ("port-0", "https://gw.example.org:0", ""),
            ("private-on-lan", "https://192.168.1.20:8090", "-GatewayOnLan"),
            ("public", "https://gw.example.org:8090", ""),
            ("public-443", "https://gw.example.org", ""),
        ]
        lines = []
        for label, url, extra in cases:
            lines.append(f'pwsh -NoProfile -NonInteractive -File /w/deploy/peer-node/setup.ps1 -GatewayUrl "{url}" '
                         f'-GatewayId g1 -PubKeyFile /w/deploy/peer-node/pk -TokenFile /w/deploy/peer-node/tok -NoStart -NoGatewayCheck -Yes -Force {extra} '
                         f'>/tmp/out 2>&1; echo "CASE {label} $?"; sed "s/^/  | /" /tmp/out')
        # SECURITY: no network, no capabilities, read-only root; the copy is mounted read-only, so no case can
        # write anything (the refusals must happen before any write anyway).
        r = subprocess.run(["docker", "run", "--rm", "--network", "none", "--cap-drop", "ALL",
                            "--security-opt", "no-new-privileges", "--read-only", "--tmpfs", "/tmp", "-e", "HOME=/tmp",
                            "-e", "PATH=/w/bin:/opt/microsoft/powershell/7:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
                            "-v", f"{d}:/w:ro", "--entrypoint", "sh", PWSH_IMAGE, "-c", "\n".join(lines)],
                           capture_output=True, text=True, timeout=600)
        cls.out = r.stdout + r.stderr
        cls.rc = {}
        for line in cls.out.splitlines():
            if line.startswith("CASE "):
                _, label, code = line.split()
                cls.rc[label] = int(code)

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    def test_refusals(self):
        for label in ("private", "private-bridge", "loopback-on-lan", "localhost-on-lan", "link-local-on-lan", "port-0"):
            self.assertEqual(self.rc.get(label), 2, label + "\n" + self.out)
        self.assertIn("-GatewayOnLan if the gateway really is on your LAN", self.out)
        self.assertIn("a loopback or link-local gateway cannot be reached", self.out)

    def test_allowed_values_pass_the_address_rules(self):
        for label in ("private-on-lan", "public", "public-443"):
            self.assertIn(label, self.rc, self.out)
            self.assertNotEqual(self.rc[label], 2, label + "\n" + self.out)
            block = self.out.split("CASE " + label, 1)[1].split("CASE ", 1)[0]
            self.assertNotIn("private address", block)
            # It went on to step 5 (the owner-only secrets folder), which needs Windows: past every check.
            self.assertIn("DirectorySecurity", block, label + block)


if __name__ == "__main__":
    unittest.main()
