#!/usr/bin/env python3
"""Tests for setup.sh --role dev-orchestrator and --slots (ADR-039 M4, EXPERIMENTAL).

Purpose: run the real deploy/volunteer/setup.sh in a throw-away copy with the stub programs of
test_volunteer_gateway_sandbox.py (no Docker daemon, no network) and --no-start, and check what the Dev-Orchestrator
role writes and refuses:
  * the role is a gateway-only setup (no node container) with GATEWAY_ROLE=dev-orchestrator, the eight
    GATEWAY_ORCH_SLOTS_* caps (defaults, or lowered by --slots), P2P_GATEWAY_ROLE for the desktop app, approval off
    (slot nodes are measured instead) and the node port open;
  * a plain gateway writes none of it;
  * reach defaults (ADR-026 / ADR-037): public STUN on by default, and --relay / --rendezvous for a hub behind NAT;
  * refusals (fail closed): --slots without the role, a raised cap, an unknown pool, a pool twice, a malformed entry,
    and everything that would open the hub to other people (--open-enrollment, --master on, --website,
    --accounts-homes).
Trust boundaries exercised: operator options (CWE-20, CWE-88); NIST AC-6 / AC-3 (owner-only hub); lower-only caps
(CWE-1188).
Security: the stubs print fixed values; no real key is made.
Run: python3 -I scripts/test_volunteer_dev_orchestrator.py   (standard library only)
"""
import sys
import unittest
from pathlib import Path

# The harness (stub engine, throw-away copy, settings, ok, refused) lives in test_volunteer_gateway_sandbox.py; -I
# leaves this folder off sys.path, so it is added explicitly (a fixed path inside the repository, not user input).
sys.path.insert(0, str(Path(__file__).resolve().parent))
import test_volunteer_gateway_sandbox as harness  # noqa: E402

POOLS = ["BIG_NEXUS", "BIG_OLLAMA", "MEDIUM_NEXUS", "MEDIUM_OLLAMA", "SMALL_NEXUS", "SMALL_OLLAMA", "TOOLS",
         "TOOLS_PER_OS"]
DEFAULTS = [10, 5, 20, 10, 40, 20, 12, 3]  # plan section 4.2, Pheonix's numbers


class DevOrchestrator(harness.GatewaySandbox):
    """The M4 setup tests, on the P3 harness. The inherited P3 tests are switched off below."""

    def orch(self, *more: str):
        return self.run_setup("--role", "dev-orchestrator", "--public-host", "orch.example.org", *more)

    def caps(self) -> list:
        s = self.settings()
        return [int(s[f"GATEWAY_ORCH_SLOTS_{p}"]) for p in POOLS]


for _name in [n for n in dir(harness.GatewaySandbox) if n.startswith("test_")]:
    setattr(DevOrchestrator, _name, None)  # not callable, so unittest does not collect it


def _test(fn):
    """Adds an M4 test method to DevOrchestrator."""
    setattr(DevOrchestrator, fn.__name__, fn)
    return fn


@_test
def test_role_writes_the_mode_and_default_caps(self) -> None:
    r = self.orch()
    self.ok(r)
    s = self.settings()
    self.assertEqual(s["GATEWAY_ROLE"], "dev-orchestrator")
    self.assertEqual(s["P2P_GATEWAY_ROLE"], "dev-orchestrator")
    self.assertEqual(self.caps(), DEFAULTS)
    # A gateway-only setup: no node container, node port open, slot nodes measured instead of approved.
    self.assertEqual(s["P2P_NODE_SCALE"], "0")
    self.assertEqual(s["GATEWAY_NODE_BIND"], "0.0.0.0")
    self.assertEqual((s["GATEWAY_NODE_REQUIRE_APPROVAL"], s["GATEWAY_NODE_APPROVALS_FILE"]), ("false", ""))
    # SECURITY: nothing opens it to other people (NIST AC-6).
    self.assertEqual((s["GATEWAY_NODE_OPEN_ENROLLMENT"], s["GATEWAY_DISCOVERY_ENROLLMENT"]), ("false", "closed"))
    self.assertEqual(s["P2P_MASTER"], "off")
    self.assertIn("role dev-orchestrator", r.stdout)


@_test
def test_slots_lower_the_caps(self) -> None:
    self.ok(self.orch("--slots", "big-ollama=2,tools=4,small-nexus=0,tools-per-os=01"))
    self.assertEqual(self.caps(), [10, 2, 20, 10, 0, 20, 4, 1])


@_test
def test_plain_gateway_writes_no_orchestrator_setting(self) -> None:
    self.ok(self.gateway())
    s = self.settings()
    for k in ["GATEWAY_ROLE", "P2P_GATEWAY_ROLE", *[f"GATEWAY_ORCH_SLOTS_{p}" for p in POOLS]]:
        self.assertNotIn(k, s)
    self.assertEqual(s["GATEWAY_NODE_REQUIRE_APPROVAL"], "true")


@_test
def test_refusals(self) -> None:
    self.refused(self.gateway("--slots", "tools=2"), 1, "--slots is for --role dev-orchestrator")
    for slots, why in [
        ("big-ollama=6", "can only be lowered (at most 5)"),
        ("tools-per-os=4", "at most 3"),
        ("huge=1", "unknown pool huge"),
        ("tools=1,tools=2", "listed twice"),
        ("tools", "POOL=N"),
        ("tools=-1", "POOL=N"),
        ("tools=1;x", "POOL=N"),
        ("tools=1000", "POOL=N"),
    ]:
        with self.subTest(slots=slots):
            self.refused(self.orch("--force", "--slots", slots), 2, why)
    # SECURITY: owner-only (NIST AC-6, AC-3); the gateway refuses these at start too (orchestrator.go).
    self.refused(self.orch("--master", "on"), 1, "--master")
    self.refused(self.orch("--website", "--website-admin-email", "a@example.org"), 1, "--website")
    self.refused(self.orch("--accounts-homes", "https://acc.example.org|" + "A" * 43, "--gateway-id", "orch-1"), 1,
                 "--accounts-homes")
    self.refused(self.orch("--open-enrollment", "--advertise-to", "https://dir.example.org"), 1, "slots, not --open-enrollment")
    # It runs no node, like role gateway.
    self.refused(self.orch("--ollama", "bundled"), 1, "runs no node")


@_test
def test_app_switch_is_the_same_role(self) -> None:
    """--role gateway --dev-orchestrator (the desktop app's switch) writes what --role dev-orchestrator writes."""
    self.ok(self.gateway("--dev-orchestrator", "--slots", "tools=2"))
    s = self.settings()
    self.assertEqual(s["GATEWAY_ROLE"], "dev-orchestrator")
    self.assertEqual(self.caps(), [10, 5, 20, 10, 40, 20, 2, 3])
    self.refused(self.run_setup("--role", "both", "--ollama", "bundled", "--dev-orchestrator"), 1,
                 "--dev-orchestrator goes with --role gateway")
    self.refused(self.orch("--force", "--slots", ",".join(["tools=1"] * 9)), 2, "at most 8")


@_test
def test_reach_defaults(self) -> None:
    """Helpers' nodes reach the hub like any gateway: public STUN by default, relay and rendezvous when behind NAT."""
    self.ok(self.orch())
    s = self.settings()
    self.assertEqual(s["P2P_REACH_STUN_MODE"], "public")
    self.assertTrue(s["P2P_REACH_STUN_SERVERS"])
    self.ok(self.orch("--force", "--relay", "https://relay.example.org", "--rendezvous", "https://rv.example.org"))
    s = self.settings()
    self.assertEqual((s["P2P_REACH_RELAY"], s["P2P_REACH_RENDEZVOUS"]), ("https://relay.example.org", "https://rv.example.org"))
    self.assertEqual(s["GATEWAY_ROLE"], "dev-orchestrator")


if __name__ == "__main__":
    unittest.main()
