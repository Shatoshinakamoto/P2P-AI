"""TEST-ONLY deterministic Ollama stand-in for the compose integration stack (no model download, no GPU).

Reuses the node test mock (tests/mocks.py). It answers /api/chat with "hi there". It proves wiring
(gateway -> node -> Ollama API), NOT model quality or hardware inference. Never expose it publicly.

Slow-stream mode (added 2026-11-08 for the smoke's cancellation check): a chat or generate request whose
text contains SLOW_MARKER streams SLOW_CHUNKS small chunks SLOW_DELAY_S apart (about 20 s) instead of
answering at once, so a client that goes away does so while the node is still reading. The mock counts
the slow streams it started and the ones whose reader closed the connection early, and reports both on
GET /mock/stats. The smoke reads that to prove the node closed its Ollama request after the gateway
cancelled the job.

Inputs: HTTP requests from the node on the private compose network (port 11434, never published).
Security: test-only, no secrets, no file or shell access. Request bodies are bounded by the shared
handler's Content-Length read; the slow stream is bounded in time and stops at the first failed write.
"""
import json
import os
import sys
import threading
import time
from http.server import ThreadingHTTPServer

from tests.mocks import OllamaHandler

SLOW_MARKER = "[mock-slow-stream]"
SLOW_CHUNKS = 400
SLOW_DELAY_S = 0.05


class Mock:
    def __init__(self, models):
        self.installed = {m: "d" * 64 for m in models}
        self.loaded = set(models)  # the node advertises only loaded models
        self.requests = []
        self.pull_digest = "e" * 64
        self.lock = threading.Lock()
        self.slow_started = 0
        self.slow_aborted = 0


class ComposeOllamaHandler(OllamaHandler):
    """OllamaHandler plus the slow-stream mode and GET /mock/stats (see the module docstring)."""

    def body(self):
        # The base do_POST reads the body itself, so cache it: the slow check below reads it first.
        if not hasattr(self, "_cached_body"):
            self._cached_body = super().body()
        return self._cached_body

    def do_GET(self):
        if self.path == "/mock/stats":
            # SECURITY: two counters only (no prompts, no secrets); the port is never published.
            s = self.server.owner
            with s.lock:
                return self.reply({"slow_started": s.slow_started, "slow_aborted": s.slow_aborted})
        return super().do_GET()

    def do_POST(self):
        b = self.body()
        text = ""
        if self.path == "/api/chat":
            text = " ".join(str(m.get("content", "")) for m in b.get("messages") or [] if isinstance(m, dict))
        elif self.path == "/api/generate":
            text = str(b.get("prompt", ""))
        if SLOW_MARKER in text:
            return self.slow_stream(self.path == "/api/chat")
        return super().do_POST()

    def slow_stream(self, chat):
        """Stream SLOW_CHUNKS chunks; count the stream as aborted if a write fails before the end."""
        s = self.server.owner
        with s.lock:
            s.slow_started += 1
        self.send_response(200)
        self.send_header("Content-Type", "application/x-ndjson")
        self.end_headers()
        try:
            for i in range(SLOW_CHUNKS):
                piece = f"{i + 1} "
                if chat:
                    chunk = {"message": {"role": "assistant", "content": piece}, "done": False}
                else:
                    chunk = {"response": piece, "done": False}
                self.wfile.write(json.dumps(chunk).encode() + b"\n")
                self.wfile.flush()
                time.sleep(SLOW_DELAY_S)
            self.wfile.write(json.dumps({"done": True, "done_reason": "stop", "eval_count": SLOW_CHUNKS}).encode() + b"\n")
            self.wfile.flush()
        # SECURITY: stop at the first failed write, so a dropped reader frees this thread (CWE-400).
        except (BrokenPipeError, ConnectionResetError):
            # The reader (the node) closed the connection: it stopped this generation.
            with s.lock:
                s.slow_aborted += 1
            self.close_connection = True


def main() -> int:
    models = [m.strip() for m in os.environ.get("MOCK_OLLAMA_MODELS", "").split(",") if m.strip()]
    if not models:
        print("MOCK_OLLAMA_MODELS is required", file=sys.stderr)
        return 2
    srv = ThreadingHTTPServer(("0.0.0.0", 11434), ComposeOllamaHandler)  # container-internal network only; port not published
    srv.daemon_threads = True
    srv.owner = Mock(models)
    srv.serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
