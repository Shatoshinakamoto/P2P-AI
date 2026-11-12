#!/usr/bin/env python3
"""Unit tests for scripts/remote_gateway_e2e.py helpers (docs/commands/remote-gateway-e2e.md).

Purpose: the end-to-end script needs Docker, Go and a LAN address; these tests check, without any of them, the parts
that keep it safe: which addresses it accepts as the gateway's listen address (never public, loopback or every
interface; NIST SC-7), that saved logs lose the LAN address, paths and keys (CWE-532, CWE-200), and the leaf pin.
Run: python3 -m unittest scripts/test_remote_gateway_e2e.py
Dependencies: Python standard library only.
"""
from __future__ import annotations

import base64
import hashlib
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import remote_gateway_e2e as e2e  # noqa: E402


class LanIpTest(unittest.TestCase):
    def test_private_ranges_accepted(self):
        for ip in ("10.0.0.5", "172.16.0.1", "172.31.255.254", "192.168.1.20", "100.64.0.1", "100.127.255.1"):
            self.assertTrue(e2e.lan_ip_ok(ip), ip)

    def test_everything_else_refused(self):
        # SECURITY: public, loopback, link-local, every-interface, documentation and malformed values are refused.
        for ip in ("8.8.8.8", "127.0.0.1", "169.254.1.1", "0.0.0.0", "192.0.2.2", "172.32.0.1", "100.128.0.1",
                   "", "10.0.0", "10.0.0.256", "::1", "fd00::1", "10.0.0.1 ", "10.0.0.1/8"):
            self.assertFalse(e2e.lan_ip_ok(ip), repr(ip))


class RedactTest(unittest.TestCase):
    def test_removes_ip_paths_and_keys(self):
        work = Path("/tmp/remote-gw-e2e-abc")
        red = e2e.redactor("192.168.1.20", work, ["s3cr3t-token-value", ""])
        text = f"node at 192.168.1.20:8090 key s3cr3t-token-value files in {work}/tls and {Path.home()}/x"
        out = red(text)
        for gone in ("192.168.1.20", "s3cr3t-token-value", str(work), str(Path.home()) + "/x"):
            self.assertNotIn(gone, out)
        self.assertIn("<lan-ip>:8090", out)
        self.assertIn("<redacted>", out)
        self.assertIn("<work>/tls", out)

    def test_repo_path_redacted(self):
        red = e2e.redactor("10.0.0.2", Path("/tmp/w"), [])
        self.assertEqual(red(f"files written in {e2e.ROOT}/deploy/volunteer"), "files written in <repo>/deploy/volunteer")


class PinTest(unittest.TestCase):
    def test_pin_is_sha256_of_first_certificate(self):
        der1, der2 = b"\x30\x03\x02\x01\x01", b"\x30\x03\x02\x01\x02"

        def pem(der: bytes) -> str:
            return "-----BEGIN CERTIFICATE-----\n" + base64.b64encode(der).decode() + "\n-----END CERTIFICATE-----\n"
        self.assertEqual(e2e.leaf_pin(pem(der1) + pem(der2)), hashlib.sha256(der1).hexdigest())


class BashTest(unittest.TestCase):
    def test_given_bash_must_exist(self):
        self.assertEqual(e2e.find_bash("/no/such/bash"), "")
        self.assertEqual(e2e.find_bash(sys.executable), sys.executable)


if __name__ == "__main__":
    unittest.main()
