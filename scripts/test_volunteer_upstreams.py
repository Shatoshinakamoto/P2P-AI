#!/usr/bin/env python3
"""Tests for the ADR-039 M1c setup options (one node serving more gateways).

Purpose: run the real deploy/volunteer/setup.sh in a throw-away copy with the stub programs of
test_volunteer_gateway_sandbox.py (no Docker daemon, no network) and --no-start, and check what --also-join,
--upstream-mode and --help-dev-orchestrators write and refuse:
  * --also-join FILE runs `p2pnode --join-check` in a locked-down container with no network (a stub prints the
    checked lines), writes gateway/upstreams.json (no secret), the token into secrets/upstream_token_1 only, the CA
    file, extends the relay's exact target list (P2P_RELAY_TARGETS) and adds compose.upstreams.yml.
  * --also-join auto runs one more `p2pnode --join-pick` with the gateways already chosen on the denylist, trusts
    the advert's pin alone and writes no token (open join).
  * Refusals: another role than node, more than 7, the same gateway twice (or the main one), private, loopback and
    NAT addresses, a checker line in an unexpected form, the mode flags without --also-join, bad mode values, a main
    gateway behind NAT, and a refused join file.
Trust boundaries exercised: operator options (CWE-20); the checker's and the pick's output (CWE-93); tokens
(CWE-522, CWE-532: never on stdout or stderr); the relay's allow-list (NIST SC-7, CWE-918).
Security: the stubs print fixed values; no real key or token is used.
Run: python3 -I scripts/test_volunteer_upstreams.py   (standard library only)
"""
import json
import sys
import unittest
from pathlib import Path

# The harness (stub engine, throw-away copy, settings, ok, refused, node_args) lives in
# test_volunteer_gateway_sandbox.py; -I leaves this folder off sys.path, so it is added explicitly (a fixed path inside
# the repository, not user input). The module is imported, not its class, so unittest does not run the P3 tests here.
sys.path.insert(0, str(Path(__file__).resolve().parent))
import test_volunteer_gateway_sandbox as harness  # noqa: E402

KEY2 = "b" * 64
PIN2 = "c" * 64
TOKEN2 = "tok2-0123456789abcdef"  # a test value, not a real token
CA_PEM = "-----BEGIN CERTIFICATE-----\nMIIBszCCAVmgAwIBAgIUQ0Fhc2VkZm9yam9pbnRlc3Q=\n-----END CERTIFICATE-----"


def check_lines(url="https://gw2.example.org:8090", gid="gw-2", ca="", relays="", token=TOKEN2, role="gateway") -> str:
    """The key=value lines `p2pnode --join-check` prints for a checked join file (role since ADR-039 M4)."""
    return (f"gateway_url={url}\ngateway_id={gid}\npublic_key={KEY2}\ntls_pins={PIN2}\nca_pem_b64={ca}\n"
            f"relays={relays}\nrendezvous=\nexpires=2026-12-30T00:00:00Z\nrole={role}\nenroll_token={token}\n")


PICK = (f"attach=https://picked.example.org:8090\ngateway_id=picked-gw\npublic_key={KEY2}\ntls_pin={PIN2}\n"
        f"relays=\nadvert_id={'0f' * 20}\nmedian_ms=42\n")

# The engine stub of the P3 harness plus answers to `p2pnode --join-check` (reads the file on stdin, prints JC_OUT,
# exit JC_RC) and `--join-pick` (saves its stdin config, prints PICK_OUT).
CASES = """  *--join-check*) cat > /dev/null; printf '%s' "$JC_OUT"; exit "${JC_RC:-0}" ;;
  *--join-pick*) cat > "$PICK_IN"; printf '%s' "$PICK_OUT"; exit "${PICK_RC:-0}" ;;
"""


class Upstreams(harness.GatewaySandbox):
    """The M1c tests, on the P3 harness. The inherited P3 tests are switched off below (they run in their own file)."""

    def setUp(self) -> None:
        super().setUp()
        engine = harness.ENGINE.replace("  *gencert*)", CASES + "  *gencert*)", 1)
        for name in ("docker", "podman"):
            (self.bin / name).write_text(engine)
        self.join = self.tmp / "gw2.join"
        self.join.write_text("{}")  # the stub checker ignores the content
        self.pick_in = self.tmp / "pick.json"
        self.stub = {"JC_OUT": check_lines(), "JC_RC": "0", "PICK_OUT": PICK, "PICK_RC": "0",
                     "PICK_IN": str(self.pick_in)}

    def run_setup(self, *args: str):
        env = {"PATH": f"{self.bin}:{harness.os.environ.get('PATH', '/usr/bin:/bin')}", "HOME": str(self.tmp),
               "STUBLOG": str(self.log), "P2P_CONTAINER_ENGINE": "docker", **self.stub}
        cmd = ["bash", str(self.dir / "setup.sh"), "--no-start", "--no-build", "--no-probe", *args]
        return harness.subprocess.run(cmd, env=env, capture_output=True, text=True, timeout=60, cwd=self.dir)

    def node(self, *more: str):
        return self.run_setup("--role", "node", *self.node_args(), "--ollama", "bundled", *more)

    def upstreams(self) -> list:
        return json.loads((self.dir / "gateway" / "upstreams.json").read_text())


for _name in [n for n in dir(harness.GatewaySandbox) if n.startswith("test_")]:
    setattr(Upstreams, _name, None)  # not callable, so unittest does not collect it


def _test(fn):
    """Adds an M1c test method to Upstreams."""
    setattr(Upstreams, fn.__name__, fn)
    return fn


@_test
def test_no_also_join_writes_nothing_new(self) -> None:
    self.ok(self.node())
    s = self.settings()
    self.assertNotIn("compose.upstreams.yml", s["COMPOSE_FILE"])
    self.assertEqual((s["P2P_NODE_UPSTREAM_MODE"], s["P2P_NODE_HELP_DEV_ORCHESTRATORS"]), ("main-first", "off"))
    self.assertFalse((self.dir / "gateway" / "upstreams.json").exists())
    self.assertFalse((self.dir / "secrets" / "upstream_token_1").exists())


@_test
def test_join_file(self) -> None:
    r = self.node("--also-join", str(self.join), "--upstream-mode", "parallel", "--help-dev-orchestrators", "ask")
    self.ok(r)
    s = self.settings()
    self.assertEqual(s["COMPOSE_FILE"].split(":")[-1], "compose.upstreams.yml")
    self.assertEqual((s["P2P_NODE_UPSTREAM_MODE"], s["P2P_NODE_HELP_DEV_ORCHESTRATORS"]), ("parallel", "ask"))
    # SECURITY: the relay tunnels to exactly the main gateway and this one (NIST SC-7, CWE-918).
    self.assertEqual(s["P2P_RELAY_TARGETS"], "gw.example.org:8090,gw2.example.org:8090")
    self.assertEqual(self.upstreams(), [{
        "name": "up2", "kind": "gateway", "gateway_url": "https://gw2.example.org:8090", "gateway_id": "gw-2",
        "gateway_public_key_hex": KEY2, "enroll_token_file": "/run/secrets/upstream_token_1",
        "gateway_proxy": "http://gateway-relay:3128", "tls": {"pin_sha256": PIN2}}])
    sec = self.dir / "secrets"
    self.assertEqual((sec / "upstream_token_1").read_text(), TOKEN2)
    for i in range(2, 8):
        self.assertEqual((sec / f"upstream_token_{i}").read_text(), "")
    # SECURITY: the token is never printed (CWE-532) and never lands in a public file (CWE-522).
    self.assertNotIn(TOKEN2, r.stdout + r.stderr)
    self.assertNotIn(TOKEN2, (self.dir / ".env").read_text())
    self.assertNotIn(TOKEN2, (self.dir / "gateway" / "upstreams.json").read_text())
    # The checker ran locked down, with no network, and got the file on stdin only.
    log = [ln for ln in self.log.read_text().splitlines() if "--join-check" in ln]
    self.assertEqual(len(log), 1)
    for flag in ("--network none", "--read-only", "--cap-drop ALL", "--security-opt no-new-privileges"):
        self.assertIn(flag, log[0])
    self.assertNotIn("--mount", log[0])
    self.assertNotIn(str(self.join), log[0])


@_test
def test_join_file_with_ca(self) -> None:
    import base64
    ca = base64.b64encode((CA_PEM + "\n").encode()).decode()
    self.stub["JC_OUT"] = check_lines(ca=ca)
    self.ok(self.node("--also-join", str(self.join)))
    self.assertEqual(self.upstreams()[0]["tls"], {"pin_sha256": PIN2, "ca_file": "/gateway/upstream-up2-ca.pem"})
    self.assertEqual((self.dir / "gateway" / "upstream-up2-ca.pem").read_text().strip(), CA_PEM)
    # A CA that decodes to something other than one certificate is refused (NIST SC-12).
    two = base64.b64encode((CA_PEM + "\n" + CA_PEM + "\n").encode()).decode()
    self.stub["JC_OUT"] = check_lines(ca=two)
    self.refused(self.node("--force", "--also-join", str(self.join)), 2, "is not one certificate")


@_test
def test_same_gateway_twice_and_tokenless_file(self) -> None:
    second = self.tmp / "gw3.join"
    second.write_text("{}")
    # The stub prints the same lines for every file, so the second one is the same gateway and is refused.
    self.refused(self.node("--also-join", str(self.join), "--also-join", str(second)), 2, "listed twice")
    # A join file always carries a token (open gateways are joined with auto); a missing one is refused.
    self.stub["JC_OUT"] = check_lines(token="")
    r = self.node("--force", "--also-join", str(self.join))
    self.refused(r, 2, "token has an unexpected form")


@_test
def test_auto(self) -> None:
    r = self.node("--also-join", "auto", "--directories", "https://dir.example.org")
    self.ok(r)
    up = self.upstreams()[0]
    self.assertEqual((up["gateway_url"], up["gateway_id"], up["tls"]),
                     ("https://picked.example.org:8090", "picked-gw", {"pin_sha256": PIN2, "pin_only": True}))
    # SECURITY: no token goes to a discovered gateway (CWE-522).
    self.assertNotIn("enroll_token_file", up)
    self.assertEqual((self.dir / "secrets" / "upstream_token_1").read_text(), "")
    self.assertEqual(self.settings()["P2P_RELAY_TARGETS"], "gw.example.org:8090,picked.example.org:8090")
    cfg = json.loads(self.pick_in.read_text())
    self.assertEqual(cfg["discovery_directories"], ["https://dir.example.org"])
    self.assertEqual(cfg["discovery_denylist"], [])
    log = [ln for ln in self.log.read_text().splitlines() if "--join-pick" in ln]
    self.assertEqual(len(log), 1)
    # ADR-039 follow-up: a pick behind NAT is joined through its own relays (one P2P_RELAY_REACH_EXTRA entry).
    rid = "2b" * 20
    self.stub["PICK_OUT"] = PICK.replace("attach=https://picked.example.org:8090",
                                         f"attach=https://{rid}.reach.p2p-ai.invalid:8090").replace(
        "relays=", "relays=https://relay.example.org")
    self.ok(self.node("--force", "--also-join", "auto", "--directories", "https://dir.example.org"))
    self.assertEqual(self.settings()["P2P_RELAY_REACH_EXTRA"], f"{rid}|https://relay.example.org|")
    self.assertEqual(self.upstreams()[0]["gateway_proxy"], "http://gateway-relay:3128")
    # A relay list in an unexpected form stops setup (CWE-20).
    self.stub["PICK_OUT"] = self.stub["PICK_OUT"].replace("relays=https://relay.example.org", "relays=http://relay.example.org")
    self.refused(self.node("--force", "--also-join", "auto", "--directories", "https://dir.example.org"), 2,
                 "relays in an unexpected form")


@_test
def test_auto_orch(self) -> None:
    """ADR-039 M5: --also-join auto-orch picks a verified Dev-Orchestrator with a place for this node."""
    d = ("--directories", "https://dir.example.org")
    # SECURITY: a discovered hub is helped only with the owner's explicit "auto" (NIST AC-6).
    self.refused(self.node("--also-join", "auto-orch", *d), 1, "needs --help-dev-orchestrators auto")
    self.refused(self.node("--also-join", "auto-orch", *d, "--help-dev-orchestrators", "ask"), 1,
                 "needs --help-dev-orchestrators auto")
    self.stub["PICK_OUT"] = PICK + "role=dev-orchestrator\n"
    self.ok(self.node("--force", "--also-join", "auto-orch", *d, "--help-dev-orchestrators", "auto"))
    up = self.upstreams()[0]
    self.assertEqual((up["kind"], up["gateway_url"], up["gateway_id"]),
                     ("dev-orchestrator", "https://picked.example.org:8090", "picked-gw"))
    # SECURITY: no token goes to a discovered hub (CWE-522).
    self.assertNotIn("enroll_token_file", up)
    self.assertEqual((self.dir / "secrets" / "upstream_token_1").read_text(), "")
    cfg = json.loads(self.pick_in.read_text())
    self.assertEqual((cfg["help_dev_orchestrators"], cfg["role"]), ("auto", "both"))
    self.assertEqual(cfg["discovery_directories"], ["https://dir.example.org"])
    log = [ln for ln in self.log.read_text().splitlines() if "--join-pick-orch" in ln]
    self.assertEqual(len(log), 1)
    # A Dev-Orchestrator pick that does not name its role is refused, and so is a plain pick that names one (CWE-20).
    self.stub["PICK_OUT"] = PICK
    self.refused(self.node("--force", "--also-join", "auto-orch", *d, "--help-dev-orchestrators", "auto"), 6,
                 "did not name its role")
    self.stub["PICK_OUT"] = PICK + "role=dev-orchestrator\n"
    self.refused(self.node("--force", "--also-join", "auto", *d), 6, "unexpected role")
    self.stub["PICK_OUT"] = PICK + "role=gateway\n"
    self.refused(self.node("--force", "--also-join", "auto-orch", *d, "--help-dev-orchestrators", "auto"), 6,
                 "unexpected role")
    # ADR-039 follow-up: --master-root-keys goes into the pick config (only the master-signed verified list counts)
    # and into .env for the desktop; a malformed key is refused before anything runs (CWE-20).
    rk = "6kpsY+KcUgq+9VB7Ey7F+ZVHdq6+vnuSQh7qaRRG0iw="  # the public key of the fixed test seed 32x07
    self.stub["PICK_OUT"] = PICK + "role=dev-orchestrator\n"
    self.ok(self.node("--force", "--also-join", "auto-orch", *d, "--help-dev-orchestrators", "auto",
                      "--master-root-keys", rk + "," + rk.replace("6", "7", 1)))
    self.assertEqual(json.loads(self.pick_in.read_text())["master_root_keys"], [rk, rk.replace("6", "7", 1)])
    self.assertIn("P2P_MASTER_ROOT_KEYS=" + rk + ",", (self.dir / ".env").read_text())
    for bad in ("x", rk + ",", rk + "," + rk + "," + rk, rk[:-2] + "B=", '"]}, "x": ["' + rk):
        self.refused(self.node("--force", "--also-join", "auto-orch", *d, "--help-dev-orchestrators", "auto",
                               "--master-root-keys", bad), 2, "--master-root-keys")


@_test
def test_refusals(self) -> None:
    j = str(self.join)
    self.refused(self.run_setup("--role", "both", "--ollama", "bundled", "--also-join", j), 1, "--role node")
    self.refused(self.node(*(["--also-join", j] * 8)), 2, "at most 7")
    self.refused(self.node("--upstream-mode", "parallel"), 1, "need --also-join")
    self.refused(self.node("--help-dev-orchestrators", "auto"), 1, "need --also-join")
    self.refused(self.node("--also-join", j, "--upstream-mode", "round-robin"), 2, "--upstream-mode")
    self.refused(self.node("--also-join", j, "--help-dev-orchestrators", "yes"), 2, "--help-dev-orchestrators")
    self.refused(self.node("--also-join", str(self.tmp / "missing.join")), 2, "not a file")
    self.refused(self.node("--also-join", "auto"), 1, "needs --directories")


@_test
def test_refused_gateways(self) -> None:
    j = str(self.join)
    for url, gid, why in [
        ("https://gw.example.org:8090", "gw-2", "listed twice"),       # the main gateway's address
        ("https://gw2.example.org:8090", "gw1", "listed twice"),       # the main gateway's id
        ("https://192.168.1.5:8090", "gw-2", "private address"),
        ("https://127.0.0.1:8090", "gw-2", "loopback"),
        ("https://" + "1a" * 20 + ".reach.p2p-ai.invalid:8090", "gw-2", "names no relay or rendezvous"),
        ("https://gw2.example.org:8090\nx=1", "gw-2", "unexpected line"),
    ]:
        with self.subTest(url=url):
            self.stub["JC_OUT"] = check_lines(url=url, gid=gid)
            self.refused(self.node("--force", "--also-join", j), 2, why)
    # A public gateway that also names relays is dialled directly; its relays are not used (no reach entry).
    self.stub["JC_OUT"] = check_lines(relays="https://relay.example.org")
    self.ok(self.node("--force", "--also-join", j))
    self.assertEqual(self.settings()["P2P_RELAY_REACH_EXTRA"], "")
    # A private address is accepted with --gateway-on-lan.
    self.stub["JC_OUT"] = check_lines(url="https://192.168.1.5:8090")
    self.ok(self.node("--force", "--also-join", j, "--gateway-on-lan"))
    # A join file the checker refuses stops setup.
    self.stub["JC_RC"] = "2"
    self.refused(self.node("--force", "--also-join", j), 2, "was refused")


@_test
def test_dev_orchestrator_file(self) -> None:
    """ADR-039 M4: a Dev-Orchestrator's join file (role dev-orchestrator), owner file or slot invitation."""
    j = str(self.join)
    # A slot invitation: no token. SECURITY: only with the owner's opt-in (NIST AC-6).
    self.stub["JC_OUT"] = check_lines(token="", role="dev-orchestrator")
    self.refused(self.node("--also-join", j), 1, "--help-dev-orchestrators ask or auto")
    self.ok(self.node("--force", "--also-join", j, "--help-dev-orchestrators", "auto"))
    up = self.upstreams()[0]
    self.assertEqual(up["kind"], "dev-orchestrator")
    self.assertNotIn("enroll_token_file", up)
    self.assertEqual((self.dir / "secrets" / "upstream_token_1").read_text(), "")
    self.assertEqual(self.settings()["P2P_NODE_HELP_DEV_ORCHESTRATORS"], "auto")
    # An owner file: the token goes into the owner-only secret file, never into a public one.
    self.stub["JC_OUT"] = check_lines(role="dev-orchestrator")
    r = self.node("--force", "--also-join", j, "--help-dev-orchestrators", "ask")
    self.ok(r)
    self.assertEqual(self.upstreams()[0]["enroll_token_file"], "/run/secrets/upstream_token_1")
    self.assertEqual((self.dir / "secrets" / "upstream_token_1").read_text(), TOKEN2)
    self.assertNotIn(TOKEN2, r.stdout + r.stderr)
    # A gateway file still needs its token, and an unknown role is refused.
    self.stub["JC_OUT"] = check_lines(token="", role="gateway")
    self.refused(self.node("--force", "--also-join", j, "--help-dev-orchestrators", "auto"), 2, "token has an unexpected form")
    self.stub["JC_OUT"] = check_lines(role="hub")
    self.refused(self.node("--force", "--also-join", j, "--help-dev-orchestrators", "auto"), 2, "unexpected role")



@_test
def test_nat_upstreams(self) -> None:
    """ADR-039 follow-up: gateways and Dev-Orchestrators behind NAT as extra upstreams, each with its own relays."""
    j = str(self.join)
    rid, rid2, mid = "1a" * 20, "3c" * 20, "4d" * 20
    url = f"https://{rid}.reach.p2p-ai.invalid:8090"
    # A Dev-Orchestrator at home: a slot invitation naming its relays and rendezvous.
    self.stub["JC_OUT"] = check_lines(url=url, token="", role="dev-orchestrator", relays="https://relay.example.org,https://relay2.example.org:8443/pin/" + "e" * 64).replace(
        "rendezvous=\n", "rendezvous=https://hub.example.org\n")
    self.ok(self.node("--force", "--also-join", j, "--help-dev-orchestrators", "ask"))
    s = self.settings()
    self.assertEqual(s["P2P_RELAY_REACH_EXTRA"], f"{rid}|https://relay.example.org,https://relay2.example.org:8443/pin/{'e' * 64}|https://hub.example.org")
    self.assertEqual(s["P2P_RELAY_TARGETS"], f"gw.example.org:8090,{rid}.reach.p2p-ai.invalid:8090")
    self.assertEqual((self.upstreams()[0]["kind"], self.upstreams()[0]["gateway_url"]), ("dev-orchestrator", url))
    # Rendezvous only: needs STUN servers on the gateway relay (fail closed with --stun off).
    self.stub["JC_OUT"] = check_lines(url=url, relays="").replace("rendezvous=\n", "rendezvous=https://hub.example.org\n")
    self.refused(self.node("--force", "--also-join", j, "--stun", "off"), 1, "needs STUN servers")
    self.ok(self.node("--force", "--also-join", j))
    self.assertEqual(self.settings()["P2P_RELAY_REACH_EXTRA"], f"{rid}||https://hub.example.org")
    # SECURITY: a relay that is itself a relay name, or rendezvous in a bad form, stops setup (CWE-20, CWE-918).
    for relays, rv, why in [(f"https://{rid2}.reach.p2p-ai.invalid", "", "relay cannot be a relay name"),
                            ("https://relay.example.org", "http://hub.example.org", "rendezvous services in an unexpected form")]:
        self.stub["JC_OUT"] = check_lines(url=url, relays=relays).replace("rendezvous=\n", f"rendezvous={rv}\n")
        self.refused(self.node("--force", "--also-join", j), 2, why)
    # A main gateway behind NAT plus another one behind NAT: each keeps its own relays.
    self.stub["JC_OUT"] = check_lines(url=url, relays="https://relay.example.org")
    r = self.run_setup("--role", "node", "--gateway-url", f"https://{mid}.reach.p2p-ai.invalid:8090", "--gateway-id", "gw1",
                       "--pubkey", "a" * 64, "--token-file", str(self.token), "--gateway-relays", "https://main-relay.example.org",
                       "--ollama", "bundled", "--force", "--also-join", j)
    self.ok(r)
    s = self.settings()
    self.assertEqual((s["P2P_RELAY_REACH_RELAYS"], s["P2P_RELAY_REACH_EXTRA"]),
                     ("https://main-relay.example.org", f"{rid}|https://relay.example.org|"))
    self.assertEqual(s["P2P_RELAY_TARGETS"], f"{mid}.reach.p2p-ai.invalid:8090,{rid}.reach.p2p-ai.invalid:8090")


if __name__ == "__main__":
    unittest.main()
