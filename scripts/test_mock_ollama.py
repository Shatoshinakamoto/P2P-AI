#!/usr/bin/env python3
"""Regression tests for deploy/mock_ollama.py, the TEST-ONLY Ollama stand-in of the Compose stacks.

Purpose: the compose mock reuses the node test suite's OllamaHandler (P2P-AI-Nodes/Python/tests/
mocks.py) but has its own owner class (`Mock`). When one pull request taught the handler new owner
attributes (`sizes`, `chunk_delay`, `hang`, PR #44) after another rewrote `Mock` (PR #52), GET
/api/tags and POST /api/generate raised AttributeError and dropped the connection on main. The smoke
test still passed because chat does not touch them, so nothing caught it. These tests do:
  1. parity: every attribute the node suite's MockOllama sets for the handler also exists on `Mock`;
  2. live: every Ollama route the nodes call answers 200 with a well-formed body, served by the real
     ComposeOllamaHandler on a loopback port.

Inputs: none from outside the repository; the server binds 127.0.0.1 on an ephemeral port and is shut
down after each test. Trust boundary: none crossed (loopback only, no secrets, no files written).
Security: the tests exercise a test-only component; they also check that an unknown route gets a 404
instead of a crash (fail closed, CWE-755) and that the pull route cannot add more than one model.
Dependencies: the standard library, plus `cryptography` because the node suite's mocks import it
(the same requirement as P2P-AI-Nodes/Python/requirements.txt).
Run: python3 -I scripts/test_mock_ollama.py   (or python3 -m pytest -q scripts/test_mock_ollama.py)
"""
from __future__ import annotations

import importlib.util
import json
import sys
import threading
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
NODE_PY = ROOT / "P2P-AI-Nodes" / "Python"
MOCK_FILE = ROOT / "deploy" / "mock_ollama.py"

# The compose mock imports `tests.mocks` from the Python node, exactly as Compose runs it with
# PYTHONPATH=P2P-AI-Nodes/Python. Only repository paths are added (no cwd, which -I also drops).
if str(NODE_PY) not in sys.path:
    sys.path.insert(0, str(NODE_PY))

_SPEC = importlib.util.spec_from_file_location("compose_mock_ollama", MOCK_FILE)
if _SPEC is None or _SPEC.loader is None:
    raise RuntimeError("cannot load deploy/mock_ollama.py")
MOCK = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(MOCK)

from tests.mocks import MockOllama  # noqa: E402  (needs the sys.path entry above)

MODEL = "llama3.2:1b"
# Attributes of MockOllama that belong to its own HTTP server wrapper, not to the handler's owner API.
SERVER_ONLY = {"httpd", "url"}


class MockAttributeParity(unittest.TestCase):
    def test_compose_mock_has_every_handler_attribute(self) -> None:
        """Every owner attribute the node suite provides must exist on the compose Mock too."""
        ref = MockOllama({MODEL: "a" * 64})
        try:
            needed = set(vars(ref)) - SERVER_ONLY
        finally:
            ref.close()
        missing = sorted(a for a in needed if not hasattr(MOCK.Mock([MODEL]), a))
        self.assertEqual(missing, [], f"deploy/mock_ollama.py Mock lacks {missing}; add them to Mock.__init__")


class MockLive(unittest.TestCase):
    """Serve the real ComposeOllamaHandler on loopback and call every route a node uses."""

    def setUp(self) -> None:
        # SECURITY: loopback and an ephemeral port only, so a parallel run or the user's own Ollama
        # on 11434 is never touched.
        self.srv = ThreadingHTTPServer(("127.0.0.1", 0), MOCK.ComposeOllamaHandler)
        self.srv.daemon_threads = True
        self.srv.owner = MOCK.Mock([MODEL])
        self.base = "http://127.0.0.1:%d" % self.srv.server_address[1]
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()

    def tearDown(self) -> None:
        self.srv.shutdown()
        self.srv.server_close()

    def call(self, method: str, path: str, body: dict | None = None) -> tuple[int, bytes]:
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(self.base + path, data=data, method=method,
                                     headers={"Content-Type": "application/json"} if data else {})
        try:
            with urllib.request.urlopen(req, timeout=10) as r:
                return r.status, r.read()
        except urllib.error.HTTPError as e:
            return e.code, e.read()

    def test_tags_lists_model_with_digest_and_size(self) -> None:
        status, raw = self.call("GET", "/api/tags")
        self.assertEqual(status, 200)
        models = json.loads(raw)["models"]
        self.assertEqual([m["name"] for m in models], [MODEL])
        self.assertEqual(len(models[0]["digest"]), 64)
        self.assertEqual(models[0]["size"], 1000)

    def test_get_routes(self) -> None:
        for path in ("/api/ps", "/api/version", "/mock/stats"):
            with self.subTest(path=path):
                status, raw = self.call("GET", path)
                self.assertEqual(status, 200)
                json.loads(raw)

    def test_generate_streams_to_done(self) -> None:
        status, raw = self.call("POST", "/api/generate", {"model": MODEL, "prompt": "hello"})
        self.assertEqual(status, 200)
        lines = [json.loads(x) for x in raw.splitlines() if x.strip()]
        self.assertTrue(lines and lines[-1].get("done") is True)
        self.assertEqual(self.srv.owner.generations[MODEL], 1)

    def test_load_and_unload(self) -> None:
        # The node loads with an empty prompt and unloads with keep_alive 0 (signed load_model/unload).
        self.assertEqual(self.call("POST", "/api/generate", {"model": MODEL, "prompt": ""})[0], 200)
        self.assertIn(MODEL, self.srv.owner.loaded)
        self.assertEqual(self.call("POST", "/api/generate", {"model": MODEL, "prompt": "", "keep_alive": 0})[0], 200)
        self.assertNotIn(MODEL, self.srv.owner.loaded)

    def test_chat_streams_to_done(self) -> None:
        status, raw = self.call("POST", "/api/chat", {"model": MODEL, "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        self.assertTrue(json.loads(raw.splitlines()[-1]).get("done"))

    def test_pull_adds_exactly_one_model(self) -> None:
        status, _ = self.call("POST", "/api/pull", {"model": "other:1b"})
        self.assertEqual(status, 200)
        self.assertEqual(sorted(self.srv.owner.installed), sorted([MODEL, "other:1b"]))

    def test_unknown_routes_fail_closed(self) -> None:
        # SECURITY: an unexpected route is a 404, not a crash or a 200 (CWE-755).
        self.assertEqual(self.call("GET", "/api/unknown")[0], 404)
        self.assertEqual(self.call("POST", "/api/unknown", {})[0], 404)


if __name__ == "__main__":
    unittest.main()
