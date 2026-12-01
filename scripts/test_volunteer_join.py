#!/usr/bin/env python3
"""Tests for the ADR-037 P4 setup options (joining gateways, the public network).

Purpose: run the real deploy/volunteer/setup.sh in a throw-away copy with the stub programs of
test_volunteer_gateway_sandbox.py (no Docker daemon, no network) and --no-start, and check what it writes and refuses:
  * --serve-public-network writes P2P_NODE_SERVE_PUBLIC_NETWORK=1 (default 0) for roles both and node, and is refused
    for a gateway-only computer, which runs no node.
Trust boundaries exercised: operator options (CWE-20); NIST CM-7 (public-network work only on opt-in).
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


class Join(harness.GatewaySandbox):
    """The P4 tests, on the P3 harness. The inherited P3 tests are switched off below (they run in their own file)."""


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


if __name__ == "__main__":
    unittest.main()
