#!/usr/bin/env python3
"""Tests for the parts of scripts/compose-smoke.py that need no Docker (docs/commands/compose-smoke.md).

Purpose: check 5a of the smoke looks for the smoke's own chat in /metrics counted under its status
class, so the class must be made exactly as the gateway makes it (P2P-AI-Gateways/Go metrics.go,
statusClass). A fixed "2xx" there made the check fail in the outage phases of the Docker P2P run on
2026-11-09, where the chat fails closed with 5xx (CHANGELOG, that date).

Inputs: none from outside the repository. Security: no network, no secrets, nothing written.
Dependencies: the standard library only.
Run: python3 -I scripts/test_compose_smoke.py   (or python3 -m pytest -q scripts/test_compose_smoke.py)
"""
from __future__ import annotations

import importlib.util
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location("compose_smoke", ROOT / "scripts" / "compose-smoke.py")
cs = importlib.util.module_from_spec(spec)
spec.loader.exec_module(cs)


class StatusClass(unittest.TestCase):
    def test_matches_the_gateway(self):
        for status, want in ((200, "2xx"), (201, "2xx"), (299, "2xx"), (301, "3xx"), (401, "4xx"), (403, "4xx"),
                             (404, "4xx"), (500, "5xx"), (503, "5xx"), (599, "5xx")):
            self.assertEqual(cs.status_class(status), want, status)

    def test_nothing_written_counts_as_2xx(self):
        # metrics.go: a handler that wrote nothing made net/http send 200; values outside 200-599 too.
        for status in (0, 100, 199, 600, -1):
            self.assertEqual(cs.status_class(status), "2xx", status)

    def test_counter_sample_name(self):
        # The exact text check 5a looks for, in the gateway's render order (route, then code).
        name = f'p2p_gateway_http_requests_total{{route="inference",code="{cs.status_class(503)}"}}'
        self.assertEqual(name, 'p2p_gateway_http_requests_total{route="inference",code="5xx"}')


if __name__ == "__main__":
    unittest.main()
