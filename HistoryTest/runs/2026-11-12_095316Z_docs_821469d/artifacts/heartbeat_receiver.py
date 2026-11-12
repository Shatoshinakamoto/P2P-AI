"""One-shot local receiver for the peer agent smoke test. Binds 127.0.0.1 on a free port, writes the port to argv[1],
accepts one POST /api/gateway/heartbeat, checks the bearer token form and the body fields, answers 200 and exits 0
(1 on any mismatch). SECURITY: loopback only, 64 KiB body cap, 20 s overall timeout."""
import json, re, sys, threading
from http.server import BaseHTTPRequestHandler, HTTPServer

result = {"ok": False}

class H(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass
    def do_POST(self):
        n = min(int(self.headers.get("content-length", "0")), 65536)
        body = json.loads(self.rfile.read(n) or b"{}")
        auth_ok = re.fullmatch(r"Bearer [REDACTED:token][A-Za-z0-9_-]{20,}", self.headers.get("authorization", "")) is not None
        fields_ok = {"cpuName", "cpuCores", "ramGb", "os", "load", "loadedModels"} <= set(body)
        result["ok"] = self.path == "/api/gateway/heartbeat" and auth_ok and fields_ok
        print("path", self.path, "auth_form_ok", auth_ok, "fields", sorted(body))
        self.send_response(200); self.send_header("content-type", "application/json"); self.end_headers()
        self.wfile.write(b"{}")
        threading.Thread(target=srv.shutdown).start()

srv = HTTPServer(("127.0.0.1", 0), H)
open(sys.argv[1], "w").write(str(srv.server_address[1]))
threading.Timer(20, srv.shutdown).start()
srv.serve_forever()
sys.exit(0 if result["ok"] else 1)
