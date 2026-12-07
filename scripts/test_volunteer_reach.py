#!/usr/bin/env python3
"""Tests for the relay options of deploy/volunteer/setup.sh (ADR-026 phase 1: no port forwarding).

Purpose: run the real setup.sh in a throw-away copy of deploy/volunteer with stub `docker`, `curl` and `nvidia-smi`
programs (no Docker daemon, no network) and --no-start, and check what it writes:
  * gateway side, --relay URL: the overlay compose.reach-gateway.yml, P2P_REACH_RELAY / _KEY_VOLUME / _NAME in .env,
    the relay name added to the certificate names, --public-host optional, and the key volume name kept across a
    --force run (the relay name must not change under the nodes' join files);
  * node side, --gateway-url https://<id>.reach.p2p-ai.invalid:8090 --gateway-relays URL: the relay target is the
    relay name and P2P_RELAY_REACH_RELAYS holds the relays;
  * phase 3b: --rendezvous (gateway, with --relay) and --gateway-rendezvous (node, with --gateway-relays) land in
    P2P_REACH_RENDEZVOUS / P2P_RELAY_REACH_RENDEZVOUS;
  * rendezvous-only (2026-12-07): --rendezvous without --relay (gateway reached by hole punching only) and
    --gateway-rendezvous without --gateway-relays (node) work with STUN servers and are refused with --stun off;
    the join command setup prints names the rendezvous, not a relay;
  * refusals: --relay without --serve-nodes or for a remote gateway, http or relay-name relays, a relay name
    without --gateway-relays, relays with an ordinary gateway URL, more than 4 relays, --gateway-on-lan with a
    relay name;
  * ADR-032 phase 1: --stun-servers (any role) lands in P2P_REACH_STUN_SERVERS; bad entries (scheme, path, port out
    of range, more than 4, shell characters) are refused;
  * ADR-037: --stun public|custom|off (default public = the four TandemForge servers, P2P_REACH_STUN_MODE), a typed
    list means custom, contradictions refused; the master gateway is off by default (opt in);
  * the overlay renders with `docker compose config` when the real Compose CLI is installed (no daemon needed).
Trust boundaries exercised: operator options (CWE-20, CWE-918, CWE-319).
Security: the stub prints a fixed fake id; no key is ever made here. The token file holds a random test value.
Run: python3 -I scripts/test_volunteer_reach.py   (standard library only)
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
RELAY_NAME = FAKE_ID + ".reach.p2p-ai.invalid"

DOCKER = r"""#!/bin/sh
echo "docker $*" >> "$STUBLOG"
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


def have_compose() -> bool:
    try:
        return subprocess.run(["docker", "compose", "version"], capture_output=True, timeout=30).returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


class Reach(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="volunteer-reach-"))
        self.dir = self.tmp / "deploy" / "volunteer"
        shutil.copytree(SETUP_DIR, self.dir, ignore=shutil.ignore_patterns(".env", "secrets", "gateway", "tls"))
        shutil.copy(ROOT / "deploy" / "Dockerfile.egress", self.tmp / "deploy" / "Dockerfile.egress")
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        for name, body in (("docker", DOCKER), ("curl", CURL), ("nvidia-smi", NVIDIA)):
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
               "STUBLOG": str(self.log)}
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

    def node_args(self, url: str = "https://" + RELAY_NAME + ":8090") -> list:
        return ["--gateway-url", url, "--gateway-id", "gw1", "--pubkey", "a" * 64, "--token-file", str(self.token),
                "--ollama", "bundled"]

    # ---- gateway side ---------------------------------------------------------------------------
    def test_gateway_behind_nat(self) -> None:
        r = self.run_setup("--role", "gateway", "--relay", "https://relay.example.org:8443")
        self.ok(r)
        s = self.settings()
        self.assertIn("compose.reach-gateway.yml", s["COMPOSE_FILE"])
        self.assertEqual(s["P2P_REACH_RELAY"], "https://relay.example.org:8443")
        self.assertEqual(s["P2P_REACH_NAME"], RELAY_NAME)
        self.assertRegex(s["P2P_REACH_KEY_VOLUME"], r"^p2p-reach-key-[0-9a-f]{8}$")
        log = self.log.read_text()
        # SECURITY: the key is made in a container with no network and no capabilities (NIST SC-12).
        keygen = [l for l in log.splitlines() if "keygen" in l]
        self.assertEqual(len(keygen), 1)
        for flag in ("--network none", "--read-only", "--cap-drop ALL", "no-new-privileges"):
            self.assertIn(flag, keygen[0])
        self.assertIn(RELAY_NAME, " ".join(l for l in log.splitlines() if "gencert" in l))
        # The same volume (so the same relay name) after setup.sh --force.
        vol = s["P2P_REACH_KEY_VOLUME"]
        self.ok(self.run_setup("--force", "--role", "gateway", "--relay", "https://relay.example.org:8443"))
        self.assertEqual(self.settings()["P2P_REACH_KEY_VOLUME"], vol)

    def test_gateway_with_public_host_and_relay(self) -> None:
        self.ok(self.run_setup("--role", "gateway", "--public-host", "gw.example.org", "--relay", "https://relay.example.org"))
        gencert = " ".join(l for l in self.log.read_text().splitlines() if "gencert" in l)
        self.assertIn("gw.example.org", gencert)
        self.assertIn(RELAY_NAME, gencert)

    def test_no_relay_no_overlay(self) -> None:
        self.ok(self.run_setup("--role", "gateway", "--public-host", "gw.example.org"))
        s = self.settings()
        self.assertNotIn("compose.reach-gateway.yml", s["COMPOSE_FILE"])
        self.assertNotIn("P2P_REACH_RELAY", s)
        self.assertNotIn("keygen", self.log.read_text())

    # ---- node side ------------------------------------------------------------------------------
    def test_node_for_gateway_behind_nat(self) -> None:
        r = self.run_setup(*self.node_args(), "--gateway-relays", "https://relay.example.org/,https://r2.example.org:8443")
        self.ok(r)
        s = self.settings()
        self.assertEqual(s["P2P_RELAY_TARGETS"], RELAY_NAME + ":8090")
        self.assertEqual(s["P2P_RELAY_REACH_RELAYS"], "https://relay.example.org/,https://r2.example.org:8443")
        self.assertEqual(s["P2P_GATEWAY_NODE_URL"], "https://" + RELAY_NAME + ":8090")

    def test_rendezvous_both_sides(self) -> None:
        r = self.run_setup("--role", "gateway", "--relay", "https://relay.example.org", "--rendezvous",
                           "https://hub.example.org:8443,https://dir.example.org")
        self.ok(r)
        self.assertEqual(self.settings()["P2P_REACH_RENDEZVOUS"], "https://hub.example.org:8443,https://dir.example.org")
        self.ok(self.run_setup("--force", *self.node_args(), "--gateway-relays", "https://relay.example.org",
                               "--gateway-rendezvous", "https://hub.example.org:8443"))
        self.assertEqual(self.settings()["P2P_RELAY_REACH_RENDEZVOUS"], "https://hub.example.org:8443")

    # ---- rendezvous-only (no relay, 2026-12-07) ----------------------------------------------------
    def test_rendezvous_only_gateway(self) -> None:
        r = self.run_setup("--role", "gateway", "--rendezvous", "https://hub.example.org")
        self.ok(r)
        s = self.settings()
        self.assertIn("compose.reach-gateway.yml", s["COMPOSE_FILE"])
        self.assertEqual(s["P2P_REACH_RELAY"], "")
        self.assertEqual(s["P2P_REACH_RENDEZVOUS"], "https://hub.example.org")
        self.assertEqual(s["P2P_REACH_NAME"], RELAY_NAME)
        self.assertNotEqual(s["P2P_REACH_STUN_SERVERS"], "")  # the public set by default (ADR-037)
        self.assertIn(RELAY_NAME, " ".join(l for l in self.log.read_text().splitlines() if "gencert" in l))

    def test_rendezvous_only_node(self) -> None:
        self.ok(self.run_setup(*self.node_args(), "--gateway-rendezvous", "https://hub.example.org",
                               "--stun-servers", "203.0.113.7:3478"))
        s = self.settings()
        self.assertEqual(s["P2P_RELAY_TARGETS"], RELAY_NAME + ":8090")
        self.assertEqual(s["P2P_RELAY_REACH_RELAYS"], "")
        self.assertEqual(s["P2P_RELAY_REACH_RENDEZVOUS"], "https://hub.example.org")
        self.assertEqual(s["P2P_REACH_STUN_SERVERS"], "203.0.113.7:3478")

    def test_rendezvous_only_refusals(self) -> None:
        # SECURITY: no STUN server means nothing to punch with: refused on both sides (fail closed).
        self.refused(1, "--role", "gateway", "--rendezvous", "https://hub.example.org", "--stun", "off")
        self.refused(1, *self.node_args(), "--gateway-rendezvous", "https://hub.example.org", "--stun", "off")
        # Not for a remote gateway's node, not with an ordinary gateway URL, not without --serve-nodes.
        self.refused(1, *self.node_args(), "--rendezvous", "https://hub.example.org")
        self.refused(1, *self.node_args("https://gw.example.org:8090"), "--gateway-rendezvous", "https://hub.example.org")
        self.refused(1, "--rendezvous", "https://hub.example.org")  # role both without --serve-nodes
        self.refused(1, "--role", "gateway", "--rendezvous", "https://hub.example.org", "--open-enrollment",
                     "--advertise-to", "https://dir.example.org")

    def test_relay_without_rendezvous_is_empty(self) -> None:
        self.ok(self.run_setup("--role", "gateway", "--relay", "https://relay.example.org"))
        self.assertEqual(self.settings()["P2P_REACH_RENDEZVOUS"], "")

    def test_ordinary_node_has_no_relays(self) -> None:
        self.ok(self.run_setup(*self.node_args("https://gw.example.org:8090")))
        self.assertEqual(self.settings()["P2P_RELAY_REACH_RELAYS"], "")

    # ---- STUN servers (ADR-032 phase 1) ------------------------------------------------------------
    TF_STUN = "stun.l.google.com:19302,stun.cloudflare.com:3478,stun1.l.google.com:19302,stun.nextcloud.com:3478"

    def test_stun_servers_both_sides(self) -> None:
        self.ok(self.run_setup("--role", "gateway", "--relay", "https://relay.example.org", "--stun-servers", self.TF_STUN))
        self.assertEqual(self.settings()["P2P_REACH_STUN_SERVERS"], self.TF_STUN)
        self.assertEqual(self.settings()["P2P_REACH_STUN_MODE"], "custom")
        self.ok(self.run_setup("--force", *self.node_args(), "--gateway-relays", "https://relay.example.org",
                               "--stun-servers", "203.0.113.7:3478"))
        self.assertEqual(self.settings()["P2P_REACH_STUN_SERVERS"], "203.0.113.7:3478")

    def test_stun_public_by_default(self) -> None:
        # ADR-037 (Pheonix, 2026-11-30): STUN works without the master gateway: the public set is asked by default,
        # and setup says who sees the address (CWE-359).
        r = self.run_setup("--role", "gateway", "--public-host", "gw.example.org")
        self.ok(r)
        s = self.settings()
        self.assertEqual((s["P2P_REACH_STUN_MODE"], s["P2P_REACH_STUN_SERVERS"]), ("public", self.TF_STUN))
        self.assertIn("they see this computer's public address", r.stdout)

    def test_stun_off_asks_nobody(self) -> None:
        self.ok(self.run_setup("--role", "gateway", "--public-host", "gw.example.org", "--stun", "off"))
        s = self.settings()
        self.assertEqual((s["P2P_REACH_STUN_MODE"], s["P2P_REACH_STUN_SERVERS"]), ("off", ""))

    def test_stun_mode_contradictions_refused(self) -> None:
        gw = ("--role", "gateway", "--public-host", "gw.example.org")
        self.refused(1, *gw, "--stun", "off", "--stun-servers", "203.0.113.7:3478")
        self.refused(1, *gw, "--stun", "public", "--stun-servers", "203.0.113.7:3478")
        self.refused(1, *gw, "--stun", "custom")
        self.refused(2, *gw, "--stun", "google")

    def test_stun_servers_refused(self) -> None:
        for bad in ("stun:stun.l.google.com:19302", "stun.example.org", "stun.example.org:0", "stun.example.org:70000",
                    "stun.example.org:3478/x", "a.example.org:1;id", "-x.example.org:1", "a.example.org:1, b.example.org:2",
                    ",".join(f"s{i}.example.org:3478" for i in range(5))):
            self.refused(2, "--role", "gateway", "--public-host", "gw.example.org", "--stun-servers", bad)

    # ---- master gateway sharing (ADR-032 phase 2) -------------------------------------------------
    def test_master_off_by_default(self) -> None:
        # ADR-037: master sharing is opt in; --master on still turns it on for the gateway and its node.
        self.ok(self.run_setup("--role", "gateway", "--public-host", "gw.example.org"))
        s = self.settings()
        self.assertEqual((s["P2P_MASTER"], s["P2P_MASTER_NODE"]), ("off", "0"))
        self.ok(self.run_setup("--force", "--role", "gateway", "--public-host", "gw.example.org", "--master", "on"))
        s = self.settings()
        self.assertEqual((s["P2P_MASTER"], s["P2P_MASTER_NODE"]), ("on", "1"))

    def test_master_off_reaches_gateway_and_node_and_warns(self) -> None:
        r = self.run_setup(*self.node_args("https://gw.example.org:8090"), "--master", "off")
        self.ok(r)
        s = self.settings()
        self.assertEqual((s["P2P_MASTER"], s["P2P_MASTER_NODE"]), ("off", "0"))
        # The person is told what opting out costs (Pheonix, 2026-11-18).
        self.assertIn("not auto-discoverable", r.stdout)
        self.assertIn("port forwarding", r.stdout)

    def test_master_bad_value_refused(self) -> None:
        self.refused(2, "--role", "gateway", "--public-host", "gw.example.org", "--master", "maybe")

    # ---- refusals -------------------------------------------------------------------------------
    def refused(self, code: int, *args: str) -> None:
        r = self.run_setup(*args)
        self.assertEqual(r.returncode, code, r.stdout + r.stderr)
        self.assertFalse((self.dir / ".env").exists())

    def test_refusals(self) -> None:
        self.refused(1, "--relay", "https://relay.example.org")  # role both without --serve-nodes
        self.refused(1, *self.node_args("https://gw.example.org:8090"), "--relay", "https://relay.example.org")
        self.refused(2, "--role", "gateway", "--relay", "http://relay.example.org")
        self.refused(2, "--role", "gateway", "--relay", "https://u@relay.example.org")
        self.refused(2, "--role", "gateway", "--relay", "https://" + RELAY_NAME)
        self.refused(1, "--role", "gateway")  # neither --public-host nor --relay
        self.refused(1, *self.node_args())  # relay name without --gateway-relays
        self.refused(1, *self.node_args("https://gw.example.org:8090"), "--gateway-relays", "https://relay.example.org")
        self.refused(2, *self.node_args(), "--gateway-relays", "http://relay.example.org")
        self.refused(2, *self.node_args(), "--gateway-relays", "https://" + RELAY_NAME)
        self.refused(2, *self.node_args(), "--gateway-relays", ",".join(f"https://r{i}.example.org" for i in range(5)))
        self.refused(1, *self.node_args(), "--gateway-relays", "https://relay.example.org", "--gateway-on-lan")
        self.refused(1, "--gateway-relays", "https://relay.example.org")  # no --gateway-url
        # Phase 3b: rendezvous URLs follow the relay rules (CWE-918, CWE-319); rendezvous-only needs STUN (see above).
        self.refused(2, "--role", "gateway", "--relay", "https://relay.example.org", "--rendezvous", "http://hub.example.org")
        self.refused(2, "--role", "gateway", "--relay", "https://relay.example.org", "--rendezvous", "https://" + RELAY_NAME)
        self.refused(2, "--role", "gateway", "--relay", "https://relay.example.org", "--rendezvous",
                     ",".join(f"https://h{i}.example.org" for i in range(5)))
        self.refused(2, *self.node_args(), "--gateway-relays", "https://relay.example.org", "--gateway-rendezvous", "https://hub.example.org/x")

    # ---- the overlay renders ----------------------------------------------------------------------
    @unittest.skipUnless(have_compose(), "docker compose not installed")
    def test_overlay_renders(self) -> None:
        env = {**os.environ, "P2P_REACH_RELAY": "https://relay.example.org/", "P2P_REACH_KEY_VOLUME": "p2p-reach-key-0a0b0c0d",
               "P2P_GATEWAY_ID": "gw", "P2P_NODE_NAME": "n", "P2P_NODE_MODELS": "m", "P2P_GATEWAY_NODE_URL": "https://gateway:8090"}
        r = subprocess.run(["docker", "compose", "-f", str(SETUP_DIR / "compose.yml"), "-f",
                            str(SETUP_DIR / "compose.reach-gateway.yml"), "--profile", "gateway", "config", "--format", "json"],
                           env=env, capture_output=True, text=True, timeout=60)
        self.assertEqual(r.returncode, 0, r.stderr[-2000:])
        import json
        cfg = json.loads(r.stdout)
        agent = cfg["services"]["reach-agent"]
        self.assertEqual(set(agent["networks"]), {"reach_internal", "reach_out"})
        self.assertIn("reach_internal", cfg["services"]["gateway"]["networks"])
        self.assertEqual(agent["user"], "10008:10008")
        self.assertTrue(agent["read_only"])
        self.assertEqual(agent["cap_drop"], ["ALL"])
        self.assertEqual(agent["command"][agent["command"].index("--forward") + 1], "8090=gateway:8090")
        # Phase 3b: no rendezvous set renders as an empty --rendezvous value, which the agent reads as none.
        self.assertEqual(agent["command"][agent["command"].index("--rendezvous") + 1], "")
        # ADR-037: master sharing defaults to off (opt in).
        self.assertEqual(cfg["services"]["gateway"]["environment"]["GATEWAY_MASTER"], "off")
        # Rendered without setup's .env: no STUN list renders as an empty --stun value (the agent reads it as none).
        # Setup always writes P2P_REACH_STUN_SERVERS (the public set by default, ADR-037; test_stun_public_by_default).
        self.assertEqual(agent["command"][agent["command"].index("--stun") + 1], "")
        self.assertTrue(cfg["networks"]["reach_internal"]["internal"])
        self.assertEqual(cfg["volumes"]["reach_key"]["name"], "p2p-reach-key-0a0b0c0d")
        # Rendezvous-only (2026-12-07): no relay renders as an empty --relay value (the agent then punches only).
        env2 = {**env, "P2P_REACH_RELAY": "", "P2P_REACH_RENDEZVOUS": "https://hub.example.org",
                "P2P_REACH_STUN_SERVERS": "203.0.113.7:3478"}
        r = subprocess.run(["docker", "compose", "-f", str(SETUP_DIR / "compose.yml"), "-f",
                            str(SETUP_DIR / "compose.reach-gateway.yml"), "--profile", "gateway", "config", "--format", "json"],
                           env=env2, capture_output=True, text=True, timeout=60)
        self.assertEqual(r.returncode, 0, r.stderr[-2000:])
        cmd = json.loads(r.stdout)["services"]["reach-agent"]["command"]
        self.assertEqual(cmd[cmd.index("--relay") + 1], "")
        self.assertEqual(cmd[cmd.index("--rendezvous") + 1], "https://hub.example.org")


if __name__ == "__main__":
    unittest.main(verbosity=2)
