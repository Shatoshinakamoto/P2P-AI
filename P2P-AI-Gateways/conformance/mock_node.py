#!/usr/bin/env python3
"""mock_node.py -- a deterministic stand-in for an Ollama node, used by the gateway conformance suite.

Purpose: the conformance runner (run.py) starts one of these on loopback and points a gateway at it, either as the
gateway's static local node (GATEWAY_OLLAMA_URL) or as an HTTP-registered node (POST /v1/nodes/register). Every answer
is fixed, so the same fixture gives the same result on every gateway.

Inputs and trust boundaries: HTTP requests from the gateway under test on 127.0.0.1 only. The mock is test code: it
never runs anything a request contains, it bounds the request body it reads, and it binds to loopback so nothing
outside the machine can reach it.

Routes (Ollama API subset that all four gateways use):
    GET  /api/tags, /api/version, /api/ps
    POST /api/chat, /api/generate (stream or not), /api/show (with a modelfile and a license, which gateways must not
         pass on), /api/embed, /api/embeddings
    GET  /_mock/requests  -- what the gateway sent (headers without credentials), for checks such as "the client's key
                             was never forwarded"

Behaviour switches, read from the last user message (fixtures use them, gateways pass them through unchanged):
    "TOOLCALL"  -> the model answers with two tool calls, one declared by the fixture and one not
    "FAIL500"   -> the node answers 500 before any byte, so the gateway must fail over or answer 502/503
A mock started with fail_all=True answers 500 to every POST (a broken node, for failover checks).

Security controls:
    - CWE-770: request bodies over 1 MiB are refused with 413 and not read.
    - CWE-532: the request log keeps header names and only non-secret values; Authorization, x-api-key and
      X-P2P-Signature values are replaced by "<redacted>".
    - NIST SC-7: binds to 127.0.0.1 only.

Dependencies: Python 3.9+ standard library only (no third-party code in a test double).
"""
from __future__ import annotations

import json
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

MODEL = "conformance-model:1b"
REPLY = "conformance reply"
MAX_BODY = 1 << 20  # SECURITY: bound what the mock reads (CWE-770)
SECRET_HEADERS = {"authorization", "x-api-key", "x-p2p-signature"}


class MockState:
    """Requests the mock has seen, newest last, capped at 200 entries (thread-safe)."""

    def __init__(self) -> None:
        self.lock = threading.Lock()
        self.requests: list[dict] = []

    def record(self, method: str, path: str, headers: dict, body: dict | None) -> None:
        with self.lock:
            self.requests.append({"method": method, "path": path, "headers": headers, "body": body})
            del self.requests[:-200]

    def snapshot(self) -> list[dict]:
        with self.lock:
            return list(self.requests)


def _last_user_text(body: dict) -> str:
    """Return the text of the last user message (chat) or the prompt (generate); empty when absent."""
    msgs = body.get("messages")
    if isinstance(msgs, list):
        for m in reversed(msgs):
            if isinstance(m, dict) and m.get("role") == "user" and isinstance(m.get("content"), str):
                return m["content"]
    p = body.get("prompt")
    return p if isinstance(p, str) else ""


def make_handler(state: MockState, fail_all: bool = False):
    """Build the request handler class bound to one MockState; fail_all makes every POST answer 500."""

    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, fmt, *args):  # keep the runner's output readable
            return

        def _send(self, status: int, obj, content_type: str = "application/json") -> None:
            data = obj if isinstance(obj, bytes) else json.dumps(obj).encode()
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def _stream(self, chunks: list[dict]) -> None:
            """Send NDJSON chunks with chunked transfer encoding, as Ollama does."""
            self.send_response(200)
            self.send_header("Content-Type", "application/x-ndjson")
            self.send_header("Transfer-Encoding", "chunked")
            self.end_headers()
            for c in chunks:
                line = (json.dumps(c) + "\n").encode()
                self.wfile.write(b"%x\r\n%s\r\n" % (len(line), line))
                self.wfile.flush()
            self.wfile.write(b"0\r\n\r\n")

        def _read_json(self) -> dict | None:
            n = int(self.headers.get("Content-Length") or 0)
            if n > MAX_BODY:
                self._send(413, {"error": "too large"})
                return None
            raw = self.rfile.read(n) if n else b""
            if self.headers.get("Content-Encoding", "").lower() == "gzip":
                import gzip
                raw = gzip.decompress(raw)  # gateways may gzip bodies to nodes that accept it
            try:
                body = json.loads(raw or b"{}")
            except ValueError:
                self._send(400, {"error": "bad json"})
                return None
            return body if isinstance(body, dict) else {}

        def _record(self, body) -> None:
            # SECURITY: never keep credential values in the request log (CWE-532).
            hdrs = {k.lower(): ("<redacted>" if k.lower() in SECRET_HEADERS else v) for k, v in self.headers.items()}
            state.record(self.command, self.path, hdrs, body)

        def do_GET(self):  # http.server calls do_GET by this name
            self._record(None)
            if self.path == "/api/tags":
                self._send(200, {"models": [{"name": MODEL, "model": MODEL, "size": 1_000_000_000,
                                             "digest": "0" * 64, "details": {"parameter_size": "1B"}}]})
            elif self.path == "/api/version":
                self._send(200, {"version": "0.0.0-conformance"})
            elif self.path == "/api/ps":
                self._send(200, {"models": []})
            elif self.path == "/_mock/requests":
                self._send(200, {"requests": state.snapshot()})
            else:
                self._send(404, {"error": "not found"})

        def do_POST(self):
            body = self._read_json()
            if body is None:
                return
            self._record(body)
            text = _last_user_text(body)
            if fail_all or "FAIL500" in text:
                self._send(500, {"error": "mock failure"})
                return
            model = body.get("model") or MODEL
            now = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
            if self.path == "/api/chat":
                msg = {"role": "assistant", "content": REPLY}
                if "TOOLCALL" in text:
                    msg = {"role": "assistant", "content": "", "tool_calls": [
                        {"function": {"name": "get_weather", "arguments": {"city": "Paris"}}},
                        {"function": {"name": "undeclared_tool", "arguments": {}}},
                    ]}
                final = {"model": model, "created_at": now, "message": msg, "done": True, "done_reason": "stop",
                         "prompt_eval_count": 7, "eval_count": 3}
                if body.get("stream") is False:
                    self._send(200, final)
                    return
                parts = [{"model": model, "created_at": now, "message": {"role": "assistant", "content": w},
                          "done": False} for w in ("conformance ", "reply")] if "TOOLCALL" not in text else []
                last = dict(final)
                if "TOOLCALL" not in text:
                    last["message"] = {"role": "assistant", "content": ""}
                self._stream(parts + [last])
            elif self.path == "/api/generate":
                final = {"model": model, "created_at": now, "response": REPLY, "done": True, "done_reason": "stop",
                         "prompt_eval_count": 5, "eval_count": 2}
                if body.get("stream") is False:
                    self._send(200, final)
                    return
                last = dict(final)
                last["response"] = ""
                self._stream([{"model": model, "created_at": now, "response": REPLY, "done": False}, last])
            elif self.path == "/api/show":
                # modelfile and license are here so the suite can check that no gateway passes them on.
                self._send(200, {"details": {"family": "mock", "parameter_size": "1B"}, "model_info": {},
                                 "modelfile": "FROM mock", "license": "mock licence text"})
            elif self.path in ("/api/embed", "/api/embeddings"):
                inp = body.get("input", body.get("prompt", ""))
                n = len(inp) if isinstance(inp, list) else 1
                vecs = [[0.1, 0.2, 0.3] for _ in range(n)]
                if self.path == "/api/embed":
                    self._send(200, {"model": model, "embeddings": vecs, "prompt_eval_count": 4})
                else:
                    self._send(200, {"embedding": vecs[0]})
            else:
                self._send(404, {"error": "not found"})

    return Handler


def start(port: int = 0, fail_all: bool = False) -> tuple[ThreadingHTTPServer, MockState]:
    """Start the mock on 127.0.0.1:port (0 = any free port) in a daemon thread; return the server and its state.

    fail_all: answer 500 to every POST (a broken node). GET routes keep working, so the node still lists models.
    """
    state = MockState()
    srv = ThreadingHTTPServer(("127.0.0.1", port), make_handler(state, fail_all))  # SECURITY: loopback only (SC-7)
    srv.daemon_threads = True
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv, state


if __name__ == "__main__":
    import sys
    s, _ = start(int(sys.argv[1]) if len(sys.argv) > 1 else 11434)
    print(f"mock node on http://127.0.0.1:{s.server_address[1]}", flush=True)
    try:
        threading.Event().wait()
    except KeyboardInterrupt:
        pass
