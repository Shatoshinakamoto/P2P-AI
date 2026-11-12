"""Tests for deploy/volunteer/isolation_probe.py: target validation, route parsing and the verdict.

The probe is the check that the all-in-one volunteer stack keeps containers off the LAN
(docs/commands/isolation-probe.md). These tests run it against loopback only: a listening socket for
a target that must be reachable, a closed port for one that must not, and a fake routing table.
SECURITY tests: malformed targets are refused without echoing them (CWE-20, CWE-117); a default route,
a reachable must-fail target or a host service answering on the bridge address turns the verdict to
NOT_ISOLATED, while a named peer container on that address does not (NIST SC-7).
Run: python3 -m unittest scripts/test_isolation_probe.py
"""
import io
import json
import os
import socket
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "deploy", "volunteer"))
import isolation_probe as ip  # noqa: E402

ROUTE_HEADER = "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n"
# 172.20.0.0/16 on eth0, as Docker writes it for an internal network (no default route).
ROUTE_INTERNAL = ROUTE_HEADER + "eth0\t000014AC\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0\n"
ROUTE_DEFAULT = ROUTE_INTERNAL + "eth0\t00000000\t010014AC\t0003\t0\t0\t0\t00000000\t0\t0\t0\n"
# 127.0.0.0/8 on eth0: makes the probe's "host side of the bridge" guess 127.0.0.1, so the tests never
# depend on what this test machine's own networks answer.
ROUTE_LOOPBACK = ROUTE_HEADER + "eth0\t0000007F\t00000000\t0001\t0\t0\t0\t000000FF\t0\t0\t0\n"


def closed_port():
    """A loopback port nothing listens on."""
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


class ProbeTest(unittest.TestCase):
    def setUp(self):
        self.srv = socket.socket()
        self.srv.bind(("127.0.0.1", 0))
        self.srv.listen(8)
        self.addCleanup(self.srv.close)
        self.open_port = self.srv.getsockname()[1]
        fd, self.route = tempfile.mkstemp()
        os.close(fd)
        self.addCleanup(os.remove, self.route)

    def run_probe(self, env, table=ROUTE_LOOPBACK, host_ports=None, reverse=lambda _ip: ""):
        with open(self.route, "w", encoding="ascii") as f:
            f.write(table)
        out = io.StringIO()
        # The gateway guess comes from the fake table and is tried on one closed loopback port only (unless
        # a test passes host_ports); dns_name "invalid." never resolves; reverse names no peer by default.
        self.closed = closed_port()
        code = ip.main(env, out, always=(), route_path=self.route, dns_name="invalid.",
                       host_ports=host_ports or (self.closed,), reverse=reverse)
        return code, [json.loads(x) for x in out.getvalue().splitlines()]

    def test_parse_targets(self):
        self.assertEqual(ip.parse_targets("gateway:8090, 10.0.0.1:80"), [("gateway", 8090), ("10.0.0.1", 80)])
        for bad in ("gateway", "gateway:0", "gateway:70000", "-bad:80", "a b:80", "x:y", "x:80;rm"):
            with self.assertRaises(ValueError) as cm:
                ip.parse_targets(bad)
            self.assertNotIn(bad, str(cm.exception))  # SECURITY: never echoed (CWE-117)
        with self.assertRaises(ValueError):
            ip.parse_targets(",".join("h%d:80" % i for i in range(65)))

    def test_routes(self):
        with open(self.route, "w", encoding="ascii") as f:
            f.write(ROUTE_INTERNAL)
        self.assertEqual(ip.routes(self.route), (False, ["172.20.0.1"]))
        with open(self.route, "w", encoding="ascii") as f:
            f.write(ROUTE_DEFAULT)
        self.assertEqual(ip.routes(self.route), (True, ["172.20.0.1"]))
        self.assertEqual(ip.routes(self.route + ".missing"), (False, []))

    def test_isolated(self):
        env = {"PROBE_NAME": "backend", "PROBE_TIMEOUT_S": "1",
               "PROBE_MUST_PASS": "127.0.0.1:%d" % self.open_port,
               "PROBE_MUST_FAIL": "127.0.0.1:%d" % closed_port()}
        code, lines = self.run_probe(env)
        self.assertEqual(code, 0, lines)
        self.assertEqual(lines[-1]["verdict"], "isolated")
        self.assertTrue(any(r.get("target") == "127.0.0.1:%d" % self.closed for r in lines))

    def test_reachable_must_fail_target_is_a_finding(self):
        env = {"PROBE_NAME": "web_internal", "PROBE_TIMEOUT_S": "1", "PROBE_MUST_FAIL": "127.0.0.1:%d" % self.open_port}
        code, lines = self.run_probe(env)
        self.assertEqual(code, 1)
        self.assertEqual(lines[-1]["verdict"], "NOT_ISOLATED")

    def test_unreachable_must_pass_target_fails(self):
        code, lines = self.run_probe({"PROBE_NAME": "gw_internal", "PROBE_TIMEOUT_S": "1",
                                      "PROBE_MUST_PASS": "127.0.0.1:%d" % closed_port()})
        self.assertEqual(code, 1)

    def test_default_route_is_a_finding(self):
        table = ROUTE_LOOPBACK + "eth0\t00000000\t0100007F\t0003\t0\t0\t0\t00000000\t0\t0\t0\n"
        code, lines = self.run_probe({"PROBE_NAME": "backend", "PROBE_TIMEOUT_S": "1"}, table)
        self.assertEqual(code, 1)
        self.assertEqual([r for r in lines if r.get("check") == "route"][0]["ok"], False)

    def test_host_service_on_the_bridge_address_is_a_finding(self):
        # SECURITY: the gap found on 2026-11-12: a host service listening on all addresses answers on the
        # bridge's .1 address. A guess with no peer name that accepts a connection is NOT_ISOLATED.
        code, lines = self.run_probe({"PROBE_NAME": "backend", "PROBE_TIMEOUT_S": "1"},
                                     host_ports=(self.open_port,))
        self.assertEqual(code, 1)
        bad = [r for r in lines if r.get("check") == "tcp" and not r["ok"]]
        self.assertEqual([r["target"] for r in bad], ["127.0.0.1:%d" % self.open_port])

    def test_named_peer_on_the_bridge_address_is_not_a_finding(self):
        # With inhibit_ipv4 the first container gets .1; Docker's DNS names it, so its open ports are a
        # peer's, not the host's.
        code, lines = self.run_probe({"PROBE_NAME": "backend", "PROBE_TIMEOUT_S": "1"},
                                     host_ports=(self.open_port,), reverse=lambda _ip: "ollama-1.backend")
        self.assertEqual(code, 0, lines)
        guess = [r for r in lines if r.get("check") == "gateway_guess"]
        self.assertEqual(guess, [{"probe": "backend", "check": "gateway_guess", "target": "127.0.0.1",
                                  "expect": "host_or_peer", "ok": True, "detail": "peer_container"}])
        self.assertFalse(any(r.get("target") == "127.0.0.1:%d" % self.open_port for r in lines))

    def test_bad_configuration(self):
        for env in ({"PROBE_NAME": "Bad Name"}, {"PROBE_TIMEOUT_S": "0"}, {"PROBE_MUST_FAIL": "nope"},
                    {"PROBE_DNS_MUST_FAIL": "yes"}):
            code, lines = self.run_probe(env)
            self.assertEqual(code, 2)
            self.assertNotIn("nope", json.dumps(lines))


if __name__ == "__main__":
    unittest.main()
