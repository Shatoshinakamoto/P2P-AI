#!/usr/bin/env python3
"""Unit tests for Docker Compose network-name normalization."""
from __future__ import annotations

import importlib.util
import unittest
from pathlib import Path

CHECKER = Path(__file__).with_name("p2p-network-check.py")
SPEC = importlib.util.spec_from_file_location("p2p_network_check", CHECKER)
if SPEC is None or SPEC.loader is None:
    raise RuntimeError("cannot load p2p-network-check.py")
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class NetworkNameTests(unittest.TestCase):
    def test_preserves_network_names_with_multiple_underscores(self):
        networks = {
            "p2p-ai-p2p-a1b2c3_web_control": {},
            "p2p-ai-p2p-a1b2c3_gateway_bridge": {},
            "p2p-ai-p2p-a1b2c3_provider_backend": {},
            "p2p-ai-p2p-a1b2c3_provider_control": {},
        }
        self.assertEqual(
            MODULE.canonical_network_names(networks, "p2p-ai-p2p-a1b2c3"),
            {"web_control", "gateway_bridge", "provider_backend", "provider_control"},
        )

    def test_rejects_network_not_owned_by_compose_project(self):
        networks = {
            "p2p-ai-p2p-a1b2c3_web_control": {},
            "unrelated_provider_backend": {},
        }
        self.assertEqual(
            MODULE.canonical_network_names(networks, "p2p-ai-p2p-a1b2c3"),
            {"web_control", "<unexpected>:unrelated_provider_backend"},
        )

    def test_does_not_confuse_similarly_prefixed_project(self):
        networks = {"p2p-ai-p2p-a1b2c3-extra_gateway_bridge": {}}
        self.assertEqual(
            MODULE.canonical_network_names(networks, "p2p-ai-p2p-a1b2c3"),
            {"<unexpected>:p2p-ai-p2p-a1b2c3-extra_gateway_bridge"},
        )


if __name__ == "__main__":
    unittest.main(verbosity=2)
