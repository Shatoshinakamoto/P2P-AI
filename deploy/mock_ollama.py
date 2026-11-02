"""TEST-ONLY deterministic Ollama stand-in for the compose integration stack (no model download, no GPU).

Reuses the node test mock (tests/mocks.py). It answers /api/chat with "hi there". It proves wiring
(gateway -> bridge -> node -> Ollama API), NOT model quality or hardware inference. Never expose it publicly.
"""
import os
import sys
from http.server import ThreadingHTTPServer

from tests.mocks import OllamaHandler


class Mock:
    def __init__(self, models):
        self.installed = {m: "d" * 64 for m in models}
        self.loaded = set(models)  # bridge advertises only loaded models
        self.requests = []
        self.pull_digest = "e" * 64


def main() -> int:
    models = [m.strip() for m in os.environ.get("MOCK_OLLAMA_MODELS", "").split(",") if m.strip()]
    if not models:
        print("MOCK_OLLAMA_MODELS is required", file=sys.stderr)
        return 2
    srv = ThreadingHTTPServer(("0.0.0.0", 11434), OllamaHandler)  # container-internal network only; port not published
    srv.owner = Mock(models)
    srv.serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
