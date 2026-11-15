#!/usr/bin/env python3
"""ollama_replay.py -- record and replay proxy for Ollama inference calls. TEST AND EVAL STACKS ONLY.

Purpose: an Autopilot eval round on CPU spends about 80% of its time waiting for the model
(docs/features/cpu-speedups.md). When a change touches only the harness, the sandbox, the stack or other
code that does not change what the model is asked, the model's answers can be replayed from an earlier
round instead of computed again, so that round takes minutes instead of hours. This proxy sits between the
node and Ollama (deploy/compose.replay.yml):

  * record: forward every call, stream the answer back unchanged, and save each chat/generate answer under
    a key made from the request (model, messages or prompt, tools, format, options).
  * replay: answer chat/generate calls from the saved answers; a call that was never recorded gets a fixed
    503 "replay miss" (the run then fails visibly, nothing is computed).
  * hybrid: replay what was recorded and forward + record the rest, so a round that diverges from the
    recording continues on the real model.

Model-free calls (tags, version, ps, show, embed, and the node's empty-prompt load/unload) are always
forwarded. The key is computed after volatile text is normalised (sandbox job folders, run and job ids,
UUIDs, ISO timestamps, test durations), because those differ between runs of the same conversation.
Replayed answers are only valid for requests the model saw at temperature 0 with a fixed seed; a request
that differs in any other byte is a miss, so a prompt change in the engine always reaches the real model in
hybrid mode (or fails in replay mode), never a stale answer.

Inputs: HTTP from the node on the private compose network. Outputs: Ollama's answers (live or recorded) and
files in REPLAY_DIR. Env: REPLAY_MODE (record | replay | hybrid, required), REPLAY_UPSTREAM (default
http://ollama:11434), REPLAY_DIR (default /replay), REPLAY_LISTEN (0.0.0.0:11434), REPLAY_MAX_BODY (16 MiB),
REPLAY_MAX_RESPONSE (64 MiB), REPLAY_TIMEOUT_S (3600), REPLAY_NORMALIZE (1 = apply the volatile-text rules).

Security controls (CWE-918, CWE-22, CWE-20, CWE-400, CWE-117, CWE-532; NIST SC-7, SI-10, AU-9):
  * Fixed upstream (http host:port, no path or credentials), fixed method/path allow-list, two fixed headers
    forwarded, no redirects; the client cannot steer the call elsewhere (SSRF).
  * Recording files are named by the hex SHA-256 key only, inside REPLAY_DIR (no client text in paths, so no
    traversal), written atomically with mode 0600; JSON only (no pickle or other code-bearing format).
  * Bounded request and response sizes, a wall-clock timeout, strict JSON object bodies.
  * Logs: mode, route, hit/miss/recorded and byte counts; never prompts, answers or client strings.
  * Recordings hold prompts and answers (test project code); they are test data, kept out of git and images,
    and are never read by product code.
Dependencies: Python standard library only.
"""
import base64
import hashlib
import http.client
import json
import os
import re
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

MODES = ("record", "replay", "hybrid")
# Method + path allow-list (same inference surface as ollama_guard.py); everything else is refused.
ROUTES = {("GET", "/api/tags"), ("GET", "/api/version"), ("GET", "/api/ps"), ("POST", "/api/show"),
          ("POST", "/api/chat"), ("POST", "/api/generate"), ("POST", "/api/embed"), ("POST", "/api/embeddings")}
KEYED = ("/api/chat", "/api/generate")
# Request fields that decide the answer. keep_alive and stream framing do not change the content, so they
# are left out of the key (stream is kept: a streamed and a whole answer are stored and replayed separately).
KEY_FIELDS = ("model", "messages", "prompt", "system", "suffix", "tools", "format", "options", "think", "stream")
# Volatile text that differs between runs of the same conversation. Each rule is a bounded, anchored-free
# pattern with no nested quantifiers, so it cannot backtrack badly on long prompts (ReDoS, CWE-1333).
NORMALIZE = [
    (re.compile(r"job-[0-9]{1,20}"), "job-N"),
    (re.compile(r"\b(run|job|mis|prop|evt)[_-][0-9a-f]{8,64}\b"), r"\1_X"),
    (re.compile(r"\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b"), "UUID"),
    (re.compile(r"\b[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-][0-9]{2}:?[0-9]{2})?"), "TS"),
    (re.compile(r"\bin [0-9]{1,6}\.[0-9]{1,6}s\b"), "in Xs"),
    (re.compile(r"/tmp/[A-Za-z0-9_.-]{1,128}"), "/tmp/X"),
]
KEY_RE = re.compile(r"^[0-9a-f]{64}$")


class Refused(Exception):
    """A request the proxy will not handle: status and a fixed message (never client text)."""

    def __init__(self, status, message):
        super().__init__(message)
        self.status, self.message = status, message


class Config:
    """Validated settings from the environment; raises ValueError so the proxy fails closed at start-up."""

    def __init__(self, env):
        self.mode = env.get("REPLAY_MODE", "")
        if self.mode not in MODES:
            raise ValueError("REPLAY_MODE must be record, replay or hybrid")
        up = env.get("REPLAY_UPSTREAM", "http://ollama:11434")
        m = re.fullmatch(r"http://([A-Za-z0-9][A-Za-z0-9.-]{0,252}):([0-9]{1,5})", up)
        # SECURITY: plain http to one fixed host:port on the compose network; no path or credentials (CWE-918).
        if not m or not 0 < int(m.group(2)) < 65536:
            raise ValueError("REPLAY_UPSTREAM must look like http://ollama:11434")
        self.up_host, self.up_port = m.group(1), int(m.group(2))
        listen = env.get("REPLAY_LISTEN", "0.0.0.0:11434")
        lm = re.fullmatch(r"([0-9.]{7,15}):([0-9]{1,5})", listen)
        if not lm:
            raise ValueError("REPLAY_LISTEN must look like 0.0.0.0:11434")
        self.listen = (lm.group(1), int(lm.group(2)))
        self.dir = os.path.abspath(env.get("REPLAY_DIR", "/replay"))
        norm = env.get("REPLAY_NORMALIZE", "1")
        if norm not in ("0", "1"):
            raise ValueError("REPLAY_NORMALIZE must be 0 or 1")
        self.normalize = norm == "1"
        num = lambda k, d, lo, hi: min(max(int(env.get(k, d)), lo), hi)  # noqa: E731
        self.max_body = num("REPLAY_MAX_BODY", 16 << 20, 1024, 256 << 20)
        self.max_response = num("REPLAY_MAX_RESPONSE", 64 << 20, 1024, 1 << 30)
        self.timeout = num("REPLAY_TIMEOUT_S", 3600, 5, 7200)


def _norm(value, on):
    """Return value with every string normalised by NORMALIZE (recursively through lists and dicts)."""
    if not on:
        return value
    if isinstance(value, str):
        for rx, rep in NORMALIZE:
            value = rx.sub(rep, value)
        return value
    if isinstance(value, list):
        return [_norm(v, on) for v in value]
    if isinstance(value, dict):
        return {k: _norm(v, on) for k, v in value.items()}
    return value


def request_key(path, body, normalize=True):
    """SHA-256 hex key of the fields that decide an answer (canonical JSON, sorted keys)."""
    picked = {k: body[k] for k in KEY_FIELDS if k in body}
    canon = json.dumps({"path": path, "req": _norm(picked, normalize)}, sort_keys=True, separators=(",", ":"),
                       ensure_ascii=False)
    return hashlib.sha256(canon.encode("utf-8")).hexdigest()


def is_model_call(path, body):
    """True for a chat/generate call that asks the model something (not the node's empty load/unload call)."""
    if path == "/api/chat":
        return isinstance(body.get("messages"), list) and len(body["messages"]) > 0
    if path == "/api/generate":
        return isinstance(body.get("prompt"), str) and body["prompt"] != ""
    return False


class Store:
    """Recorded answers on disk: REPLAY_DIR/<key[:2]>/<key>.json, written atomically, mode 0600."""

    def __init__(self, root):
        self.root = root
        os.makedirs(root, mode=0o700, exist_ok=True)

    def _file(self, key):
        if not KEY_RE.match(key):  # SECURITY: only hex keys reach the file system (CWE-22)
            raise ValueError("bad key")
        return os.path.join(self.root, key[:2], key + ".json")

    def get(self, key, max_bytes):
        """Return (content_type, body bytes) or None when the key was never recorded or the file is bad."""
        try:
            with open(self._file(key), "rb") as f:
                raw = f.read(max_bytes * 2 + 4096)
            rec = json.loads(raw)
            body = base64.b64decode(rec["body_b64"], validate=True)
            ctype = rec["content_type"]
            if rec.get("v") != 1 or ctype not in ("application/json", "application/x-ndjson") or len(body) > max_bytes:
                return None
            return ctype, body
        except (OSError, ValueError, KeyError, TypeError):
            return None

    def put(self, key, path, ctype, body):
        """Save one answer atomically (temp file + rename), so a crash never leaves half a recording."""
        target = self._file(key)
        os.makedirs(os.path.dirname(target), mode=0o700, exist_ok=True)
        rec = {"v": 1, "path": path, "content_type": ctype, "body_b64": base64.b64encode(body).decode("ascii")}
        fd, tmp = tempfile.mkstemp(dir=os.path.dirname(target), prefix=".tmp-")
        try:
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                json.dump(rec, f)
            os.chmod(tmp, 0o600)
            os.replace(tmp, target)
        except OSError:
            try:
                os.unlink(tmp)
            except OSError:
                pass
            raise


class Stats:
    """Thread-safe counters, logged after each call (numbers only)."""

    def __init__(self):
        self.lock, self.c = threading.Lock(), {"hit": 0, "miss": 0, "recorded": 0, "forwarded": 0}

    def add(self, k):
        with self.lock:
            self.c[k] += 1
            return dict(self.c)


def make_handler(cfg, store, stats):
    """Build the request handler class bound to one configuration, store and counters."""

    class H(BaseHTTPRequestHandler):
        server_version = "ollama-replay"
        sys_version = ""
        protocol_version = "HTTP/1.0"  # close-delimited bodies: streaming without chunk framing

        def log_message(self, fmt, *args):  # SECURITY: no client-supplied text in logs (CWE-117)
            pass

        def _log(self, path, what, n=0):
            c = stats.add(what)
            sys.stderr.write("ollama-replay: %s %s %s %d bytes (hit=%d miss=%d recorded=%d forwarded=%d)\n"
                             % (cfg.mode, path, what, n, c["hit"], c["miss"], c["recorded"], c["forwarded"]))
            sys.stderr.flush()

        def _send(self, status, data=b"", ctype="application/json"):
            self.send_response(status)
            self.send_header("Content-Type", ctype)
            self.send_header("Cache-Control", "no-store")
            self.send_header("X-Content-Type-Options", "nosniff")
            self.end_headers()
            if data:
                self.wfile.write(data)

        def _handle(self):
            path = self.path.split("?", 1)[0]
            try:
                if (self.command, path) not in ROUTES:
                    raise Refused(403, "blocked by ollama-replay")
                payload, body = None, {}
                if self.command == "POST":
                    try:
                        n = int(self.headers.get("Content-Length", ""))
                    except ValueError:
                        raise Refused(411, "Content-Length required")
                    if n < 2 or n > cfg.max_body:
                        raise Refused(413, "body size not allowed")
                    payload = self.rfile.read(n)
                    try:
                        body = json.loads(payload.decode("utf-8"))
                    except (UnicodeDecodeError, ValueError, RecursionError):
                        raise Refused(400, "body must be JSON")
                    if not isinstance(body, dict):
                        raise Refused(400, "body must be a JSON object")
            except Refused as e:
                return self._send(e.status, json.dumps({"error": e.message}).encode())
            key = None
            if path in KEYED and is_model_call(path, body):
                key = request_key(path, body, cfg.normalize)
                if cfg.mode in ("replay", "hybrid"):
                    got = store.get(key, cfg.max_response)
                    if got:
                        self._send(200, got[1], got[0])
                        return self._log(path, "hit", len(got[1]))
                    if cfg.mode == "replay":
                        self._send(503, b'{"error":"replay miss"}')
                        return self._log(path, "miss")
            self._forward(path, payload, key)

        def _forward(self, path, payload, key):
            buf, sent = bytearray(), 0
            try:
                conn = http.client.HTTPConnection(cfg.up_host, cfg.up_port, timeout=cfg.timeout)
                # SECURITY: fixed method and path from the allow-list, two fixed headers, no redirects followed.
                conn.request(self.command, path, body=payload,
                             headers={"Content-Type": "application/json", "Accept": "application/json"})
                resp = conn.getresponse()
                ctype = resp.getheader("Content-Type", "").split(";")[0].strip().lower()
                if ctype not in ("application/json", "application/x-ndjson"):
                    resp.read(1024)
                    return self._send(502, b'{"error":"upstream answered unexpectedly"}')
                self._send(resp.status, b"", ctype)
                while True:
                    chunk = resp.read1(8192) if hasattr(resp, "read1") else resp.read(8192)
                    if not chunk:
                        break
                    sent += len(chunk)
                    if sent > cfg.max_response:  # SECURITY: bounded response (CWE-400); nothing is recorded
                        key = None
                        break
                    self.wfile.write(chunk)
                    self.wfile.flush()
                    if key:
                        buf += chunk
                # Only a complete, successful answer is recorded, so a failed or cut call is computed again.
                if key and resp.status == 200 and buf:
                    store.put(key, path, ctype, bytes(buf))
                    return self._log(path, "recorded", sent)
                self._log(path, "forwarded", sent)
            except (OSError, http.client.HTTPException):
                try:
                    self._send(502, b'{"error":"upstream unreachable"}')
                except OSError:
                    pass

        do_GET = do_POST = _handle

        def do_PUT(self):
            self._send(403, b'{"error":"blocked by ollama-replay"}')

        do_DELETE = do_PATCH = do_HEAD = do_OPTIONS = do_PUT

    return H


def main():
    """Validate the configuration, open the store and serve until stopped."""
    try:
        cfg = Config(os.environ)
        store = Store(cfg.dir)
    except (ValueError, OSError) as e:
        print("ollama-replay: bad configuration:", e, file=sys.stderr)
        return 2
    srv = ThreadingHTTPServer(cfg.listen, make_handler(cfg, store, Stats()))
    srv.daemon_threads = True
    print("ollama-replay: %s mode, listening on %s:%d, upstream %s:%d"
          % ((cfg.mode,) + cfg.listen + (cfg.up_host, cfg.up_port)), flush=True)
    srv.serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
