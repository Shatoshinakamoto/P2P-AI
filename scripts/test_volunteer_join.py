#!/usr/bin/env python3
"""Tests for the ADR-037 P4 setup options (joining gateways, the public network).

Purpose: run the real deploy/volunteer/setup.sh in a throw-away copy with the stub programs of
test_volunteer_gateway_sandbox.py (no Docker daemon, no network) and --no-start, and check what it writes and refuses:
  * --serve-public-network writes P2P_NODE_SERVE_PUBLIC_NETWORK=1 (default 0) for roles both and node, and is refused
    for a gateway-only computer, which runs no node.
  * --join auto runs `p2pnode --join-pick` once (a stub prints the pick), locks the remote mode to the picked gateway,
    writes an empty token secret, pin-only trust with the advert's pin, and refuses operator gateway values, private
    directories, a pick in an unexpected form and an empty pick (exit 6).
  * --open-enrollment ("Let nodes from the public network join") writes the gateway's open enrollment, advert and
    TLS-pin settings, and is refused without --serve-nodes, a public --public-host or --directories.
Trust boundaries exercised: operator options (CWE-20); the pick's output (CWE-93); NIST CM-7 (public-network work and
open joins only on opt-in); CWE-522 (no token ever goes to a discovered gateway).
Security: the stubs print fixed values; no real key is made. The token file holds a random test value.
Run: python3 -I scripts/test_volunteer_join.py   (standard library only)
"""
import sys
import unittest
from pathlib import Path

# The harness (stub engine, throw-away copy, run_setup, settings, ok, refused) lives in
# test_volunteer_gateway_sandbox.py; -I leaves this folder off sys.path, so it is added explicitly (a fixed path inside
# the repository, not user input). The module is imported, not its class, so unittest does not run the P3 tests here.
sys.path.insert(0, str(Path(__file__).resolve().parent))
import test_volunteer_gateway_sandbox as harness  # noqa: E402


PIN = "c" * 64
KEY = "b" * 64
ADVERT = "0f" * 20
GOOD_PICK = (f"attach=https://picked.example.org:8090\ngateway_id=picked-gw\npublic_key={KEY}\ntls_pin={PIN}\n"
             f"relays=\nrendezvous=\nadvert_id={ADVERT}\nmedian_ms=42\n")

# The engine stub of the P3 harness plus an answer to `p2pnode --join-pick`: it saves the config it got on stdin and
# prints PICK_OUT with exit code PICK_RC (both set per test).
PICK_CASE = """  *--join-pick*) cat > "$PICK_IN"; printf '%s' "$PICK_OUT"; exit "${PICK_RC:-0}" ;;
"""


class Join(harness.GatewaySandbox):
    """The P4 tests, on the P3 harness. The inherited P3 tests are switched off below (they run in their own file)."""

    def setUp(self) -> None:
        super().setUp()
        engine = harness.ENGINE.replace("  *gencert*)", PICK_CASE + "  *gencert*)", 1)
        for name in ("docker", "podman"):
            (self.bin / name).write_text(engine)
        self.pick_in = self.tmp / "pick.json"
        self.pick = {"PICK_OUT": GOOD_PICK, "PICK_RC": "0", "PICK_IN": str(self.pick_in)}

    def run_setup(self, *args: str):
        env = {"PATH": f"{self.bin}:{harness.os.environ.get('PATH', '/usr/bin:/bin')}", "HOME": str(self.tmp),
               "STUBLOG": str(self.log), "P2P_CONTAINER_ENGINE": "docker", **self.pick}
        cmd = ["bash", str(self.dir / "setup.sh"), "--no-start", "--no-build", "--no-probe", *args]
        return harness.subprocess.run(cmd, env=env, capture_output=True, text=True, timeout=60, cwd=self.dir)

    def auto(self, *more: str):
        return self.run_setup("--role", "node", "--ollama", "bundled", "--join", "auto",
                              "--directories", "https://dir.example.org", *more)


for _name in [n for n in dir(harness.GatewaySandbox) if n.startswith("test_")]:
    setattr(Join, _name, None)  # not callable, so unittest does not collect it


def _test(fn):
    """Adds a P4 test method to Join."""
    setattr(Join, fn.__name__, fn)
    return fn


@_test
def test_serve_public_network_default_off(self) -> None:
    r = self.run_setup("--role", "both", "--ollama", "bundled")
    self.ok(r)
    self.assertEqual(self.settings()["P2P_NODE_SERVE_PUBLIC_NETWORK"], "0")


@_test
def test_serve_public_network_on_for_node_roles(self) -> None:
    r = self.run_setup("--role", "both", "--ollama", "bundled", "--serve-public-network")
    self.ok(r)
    self.assertEqual(self.settings()["P2P_NODE_SERVE_PUBLIC_NETWORK"], "1")
    r = self.run_setup("--force", "--role", "node", *self.node_args(), "--ollama", "bundled", "--serve-public-network")
    self.ok(r)
    self.assertEqual(self.settings()["P2P_NODE_SERVE_PUBLIC_NETWORK"], "1")


@_test
def test_serve_public_network_refused_for_gateway_only(self) -> None:
    r = self.gateway("--serve-public-network")
    self.refused(r, 1, "--serve-public-network is for roles both and node")


@_test
def test_join_auto_locks_to_the_pick(self) -> None:
    r = self.auto("--want-sandbox")
    self.ok(r)
    s = self.settings()
    self.assertEqual(s["P2P_GATEWAY_NODE_URL"], "https://picked.example.org:8090")
    self.assertEqual(s["P2P_GATEWAY_ID"], "picked-gw")
    self.assertEqual((self.dir / "gateway" / "gateway_public_key_hex").read_text().strip(), KEY)
    self.assertEqual(s["P2P_NODE_TLS_PIN_SHA256"], PIN)
    self.assertEqual(s["P2P_NODE_TLS_PIN_ONLY"], "1")
    self.assertEqual(s["P2P_NODE_OPEN_JOIN"], "1")
    self.assertEqual(s["P2P_NODE_TLS_CA_FILE"], "")
    self.assertEqual((s["P2P_JOIN"], s["P2P_DISCOVERY_DIRECTORIES"], s["P2P_WANT_SANDBOX"]),
                     ("auto", "https://dir.example.org", "1"))
    self.assertIn("compose.remote-gateway.yml", s["COMPOSE_FILE"].split(":"))
    self.assertEqual(s["P2P_RELAY_TARGETS"], "picked.example.org:8090")
    # SECURITY: no token for a discovered gateway; the secret file is empty (CWE-522).
    self.assertEqual((self.dir / "secrets" / "enroll_token").read_text(), "")
    # The pick ran once, locked down, with only allow-listed values on stdin.
    log = [ln for ln in self.log.read_text().splitlines() if "--join-pick" in ln]
    self.assertEqual(len(log), 1)
    for flag in ("--read-only", "--cap-drop ALL", "--security-opt no-new-privileges", "--config /dev/stdin"):
        self.assertIn(flag, log[0])
    self.assertNotIn("--mount", log[0])
    cfg = harness.re.sub(r"\s+", " ", self.pick_in.read_text())
    self.assertIn('"discovery": "auto"', cfg)
    self.assertIn('"discovery_directories": ["https://dir.example.org"]', cfg)
    self.assertIn('"discovery_want_sandbox": true', cfg)


@_test
def test_join_auto_without_pin_keeps_chain_trust(self) -> None:
    self.pick["PICK_OUT"] = GOOD_PICK.replace(f"tls_pin={PIN}", "tls_pin=")
    r = self.auto()
    self.ok(r)
    s = self.settings()
    self.assertEqual((s["P2P_NODE_TLS_PIN_SHA256"], s["P2P_NODE_TLS_PIN_ONLY"]), ("", "0"))
    self.assertEqual(s["P2P_WANT_SANDBOX"], "0")


@_test
def test_join_auto_through_relays(self) -> None:
    gw = "1a" * 20 + ".reach.p2p-ai.invalid"
    self.pick["PICK_OUT"] = (GOOD_PICK.replace("https://picked.example.org:8090", f"https://{gw}:8090")
                             .replace("relays=", "relays=https://relay.example.org"))
    r = self.auto()
    self.ok(r)
    self.assertEqual(self.settings()["P2P_GATEWAY_NODE_URL"], f"https://{gw}:8090")


@_test
def test_join_auto_rendezvous_only(self) -> None:
    # 2026-12-07: with STUN servers (the public set by default) the pick may be a gateway reached by hole punching only;
    # setup asks for it with --join-pick-punch and hands the rendezvous services to the relay sidecar.
    gw = "1a" * 20 + ".reach.p2p-ai.invalid"
    self.pick["PICK_OUT"] = (GOOD_PICK.replace("https://picked.example.org:8090", f"https://{gw}:8090")
                             .replace("rendezvous=", "rendezvous=https://hub.example.org"))
    self.ok(self.auto())
    s = self.settings()
    self.assertEqual((s["P2P_RELAY_REACH_RELAYS"], s["P2P_RELAY_REACH_RENDEZVOUS"]), ("", "https://hub.example.org"))
    log = [ln for ln in self.log.read_text().splitlines() if "--join-pick" in ln]
    self.assertIn("--join-pick-punch", log[-1])


@_test
def test_join_auto_stun_off_never_asks_for_punch_only(self) -> None:
    # SECURITY: with --stun off the sidecar could never punch: the pick is not allowed to return such a gateway.
    self.ok(self.auto("--stun", "off"))
    log = [ln for ln in self.log.read_text().splitlines() if "--join-pick" in ln]
    self.assertNotIn("--join-pick-punch", log[-1])


@_test
def test_join_auto_refusals(self) -> None:
    # SECURITY: operator values next to discovery are refused, not mixed (CWE-636); never a token (CWE-522).
    for extra in (["--gateway-url", "https://gw.example.org:8090"], ["--pubkey", "a" * 64],
                  ["--token-file", str(self.token)], ["--pin", PIN], ["--gateway-on-lan"]):
        self.refused(self.auto(*extra), 1, "--join auto finds the gateway")
    self.refused(self.run_setup("--role", "node", "--join", "auto"), 1, "--join auto needs --directories")
    self.refused(self.run_setup("--role", "node", "--join", "maybe"), 2, "--join: file or auto")
    for d in ("http://dir.example.org", "https://192.168.1.5", "https://localhost", "https://dir.example.org/x",
              ",".join(["https://d.example.org"] * 9), "https://" + "1a" * 20 + ".reach.p2p-ai.invalid"):
        r = self.run_setup("--role", "node", "--join", "auto", "--directories", d)
        self.assertEqual(r.returncode, 2, (d, r.stderr))
    self.refused(self.run_setup("--role", "node", *self.node_args(), "--want-sandbox"), 1, "--want-sandbox goes with --join auto")
    self.refused(self.run_setup("--role", "node", *self.node_args(), "--directories", "https://dir.example.org"), 1,
                 "--directories goes with --join auto")
    self.refused(self.run_setup("--role", "both", "--join", "auto", "--directories", "https://dir.example.org"), 1,
                 "--gateway-url is for --role node")


@_test
def test_join_auto_pick_failures(self) -> None:
    self.pick.update(PICK_OUT="", PICK_RC="1")
    self.refused(self.auto(), 6, "no open gateway qualified")
    self.assertFalse((self.dir / ".env").exists())
    # SECURITY: a pick that carries extra text or a broken value is refused (CWE-93, CWE-20).
    for bad in (GOOD_PICK + "evil=1\n", GOOD_PICK.replace("picked-gw", "picked gw"),
                GOOD_PICK.replace(f"public_key={KEY}", "public_key=xyz"), GOOD_PICK.replace(f"tls_pin={PIN}", "tls_pin=ABC"),
                GOOD_PICK.replace("https://picked.example.org:8090", "https://picked.example.org:8090/$(id)"),
                GOOD_PICK.replace("relays=", "relays=http://r.example.org"),
                GOOD_PICK.replace("rendezvous=", "rendezvous=https://h.example.org/;id")):
        self.pick.update(PICK_OUT=bad, PICK_RC="0")
        r = self.auto()
        self.assertEqual(r.returncode, 6, (bad, r.stdout + r.stderr))
    # A pick on a private address is refused like an operator's --gateway-url (no --gateway-on-lan with auto).
    self.pick["PICK_OUT"] = GOOD_PICK.replace("picked.example.org", "10.0.0.5")
    self.refused(self.auto(), 2, "private address")


@_test
def test_open_enrollment_writes_the_gateway_settings(self) -> None:
    r = self.gateway("--open-enrollment", "--advertise-to", "https://dir.example.org,https://dir2.example.org")
    self.ok(r)
    s = self.settings()
    self.assertEqual(s["GATEWAY_NODE_OPEN_ENROLLMENT"], "true")
    self.assertEqual(s["GATEWAY_DISCOVERY_ADVERTISE"], "on")
    self.assertEqual(s["GATEWAY_DISCOVERY_ENROLLMENT"], "open")
    self.assertEqual(s["GATEWAY_DISCOVERY_TLS_PIN"], "auto")
    self.assertEqual(s["GATEWAY_DISCOVERY_PUBLIC_URL"], "https://gw.example.org:8090")
    self.assertEqual(s["GATEWAY_DISCOVERY_ATTACH_URL"], "https://gw.example.org:8090")
    self.assertEqual(s["P2P_DISCOVERY_DIRECTORIES"], "https://dir.example.org,https://dir2.example.org")
    self.assertEqual(s["P2P_OPEN_ENROLLMENT"], "1")
    # Approval stays on for nodes from other machines.
    self.assertEqual(s["GATEWAY_NODE_REQUIRE_APPROVAL"], "true")


@_test
def test_open_enrollment_default_off(self) -> None:
    self.ok(self.gateway())
    s = self.settings()
    self.assertEqual((s["GATEWAY_NODE_OPEN_ENROLLMENT"], s["GATEWAY_DISCOVERY_ADVERTISE"], s["GATEWAY_DISCOVERY_ENROLLMENT"],
                      s["GATEWAY_DISCOVERY_TLS_PIN"], s["GATEWAY_DISCOVERY_PUBLIC_URL"]), ("false", "off", "closed", "off", ""))
    self.assertEqual(s["P2P_JOIN"], "file")


@_test
def test_open_enrollment_refusals(self) -> None:
    d = ["--advertise-to", "https://dir.example.org"]
    self.refused(self.gateway("--open-enrollment"), 1, "--open-enrollment needs --advertise-to")
    self.refused(self.gateway("--open-enrollment", "--directories", "https://dir.example.org"), 1, "--directories goes with --join auto")
    self.refused(self.gateway("--advertise-to", "https://dir.example.org"), 1, "--advertise-to goes with --open-enrollment")
    self.refused(self.gateway("--open-enrollment", "--advertise-to", "https://10.1.2.3"), 2, "--advertise-to: https://10.1.2.3 is not a public address")
    self.refused(self.run_setup("--role", "both", "--ollama", "bundled", "--open-enrollment", *d), 1, "needs --serve-nodes")
    self.refused(self.run_setup("--role", "both", "--ollama", "bundled", "--serve-nodes", "--open-enrollment", *d), 1,
                 "needs --public-host")
    self.refused(self.run_setup("--role", "gateway", "--public-host", "192.168.1.9", "--open-enrollment", *d), 2,
                 "needs a public --public-host")
    self.refused(self.run_setup("--role", "node", *self.node_args(), "--open-enrollment", *d), 1,
                 "--open-enrollment is for roles both and gateway")


@_test
def test_operator_sign_in_settings(self) -> None:
    """NR-18 "Sign this gateway in": issuer + audience turn the operator identity on; the token never passes setup."""
    d = ["--open-enrollment", "--advertise-to", "https://dir.example.org"]
    self.ok(self.gateway(*d, "--operator-issuer", "https://accounts.example.org", "--operator-audience", "p2p-ai-directory"))
    s = self.settings()
    self.assertEqual(s["GATEWAY_DISCOVERY_OPERATOR"], "on")
    self.assertEqual(s["GATEWAY_DISCOVERY_OPERATOR_ISSUER"], "https://accounts.example.org")
    self.assertEqual(s["GATEWAY_DISCOVERY_OPERATOR_AUDIENCE"], "p2p-ai-directory")
    self.ok(self.gateway("--force", *d))
    self.assertEqual(self.settings()["GATEWAY_DISCOVERY_OPERATOR"], "off")


@_test
def test_operator_sign_in_refusals(self) -> None:
    d = ["--open-enrollment", "--advertise-to", "https://dir.example.org"]
    iss, aud = ["--operator-issuer", "https://accounts.example.org"], ["--operator-audience", "p2p-ai-directory"]
    self.refused(self.gateway(*d, *iss), 1, "--operator-issuer and --operator-audience go together")
    self.refused(self.gateway(*d, *aud), 1, "--operator-issuer and --operator-audience go together")
    self.refused(self.gateway(*iss, *aud), 1, "--operator-issuer goes with --open-enrollment")
    # SECURITY: https only, no user info or query (the refresh token goes nowhere else; CWE-319, CWE-918).
    for bad in ["http://accounts.example.org", "https://u:p@accounts.example.org", "https://a.example.org/?x=1", "https://a b"]:
        self.refused(self.gateway(*d, "--operator-issuer", bad, *aud), 2, "--operator-issuer: the account service")
    for bad in ["A", "ab", "Upper", "a b c", "x" * 129]:
        self.refused(self.gateway(*d, *iss, "--operator-audience", bad), 2, "--operator-audience: 3-128")


if __name__ == "__main__":
    unittest.main()
