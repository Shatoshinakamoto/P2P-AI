"""Fake Ollama for the pull live test: /api/pull answers after DELAY s; 'refuse-me' fails; /api/tags lists the model."""
import http.server, json, sys, time
DELAY = float(sys.argv[2]); DIGEST = sys.argv[3]
class H(http.server.BaseHTTPRequestHandler):
    def _send(self, code, obj):
        b = json.dumps(obj).encode(); self.send_response(code)
        self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(b)))
        self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        if self.path.startswith("/api/tags"):
            return self._send(200, {"models": [{"name": "live-test:1b", "digest": DIGEST}]})
        if self.path.startswith("/api/version"):
            return self._send(200, {"version": "0.0.0-fake"})
        self._send(404, {"error": "not found"})
    def do_POST(self):
        n = int(self.headers.get("Content-Length") or 0); body = json.loads(self.rfile.read(n) or b"{}")
        if self.path == "/api/pull":
            if body.get("model", "").startswith("refuse-me"):
                return self._send(500, {"error": "pull model manifest: not found"})
            time.sleep(DELAY); return self._send(200, {"status": "success"})
        self._send(404, {"error": "not found"})
    def log_message(self, *a): sys.stderr.write("fake-ollama " + (a[0] % a[1:]) + "\n")
http.server.ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
