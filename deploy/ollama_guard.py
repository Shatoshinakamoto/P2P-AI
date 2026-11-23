#!/usr/bin/env python3
"""ollama_guard.py -- allow-listing proxy between a container and an Ollama server running on the HOST.

Purpose: Docker on Windows (and macOS) cannot pass an AMD GPU into a container, so the operator can run the
native Ollama on the host (it uses the GPU) and let the node in Docker use it through host.docker.internal.
That puts an unsandboxed server one hop from a container, so everything the container may say to it goes through
this proxy, which only forwards the few inference calls a node needs and rewrites them to a safe shape.
Opt-in (deploy/compose.host-ollama.yml, setup.sh --host-ollama / setup.ps1 -HostOllama); the bundled Ollama
flow is unchanged.

Inputs: HTTP from the node on the private compose network. Output: the same calls, forwarded to GUARD_UPSTREAM
(the host Ollama), answered with a fixed set of headers. Env: GUARD_UPSTREAM (default
http://host.docker.internal:11434), GUARD_HOST_ONLY (1, the default: the upstream must be host.docker.internal;
0 lets the volunteer name another address on purpose), GUARD_LISTEN (0.0.0.0:11434), GUARD_MODELS (comma list of allowed model
names; empty = any well-formed name), GUARD_ALLOW_CLOUD (1 lets *-cloud models through; prompts then leave the
machine), GUARD_MAX_BODY (8 MiB), GUARD_MAX_RESPONSE (64 MiB), GUARD_RATE (20 requests/s), GUARD_BURST (40),
GUARD_MAX_CONCURRENT (8, and as many again for status GETs), GUARD_MAX_NUM_PREDICT (8192), GUARD_MAX_NUM_CTX (131072), GUARD_TIMEOUT_S (600),
GUARD_NUM_GPU and GUARD_NUM_THREAD (unset by default; operator-only placement options, see below), GUARD_NUM_CTX
(unset by default; the context per task of the volunteer's hardware profile, see below).

Security controls (CWE-441 confused deputy, CWE-918 SSRF, CWE-20, CWE-770, CWE-200; OWASP API4/API8; NIST SC-7, SI-10):
  * Method + path allow-list: GET /api/tags|/api/version|/api/ps and POST /api/chat|/api/generate|/api/embed|
    /api/embeddings|/api/show. Everything else (pull, push, create, delete, copy, blobs, /v1/*, the upload and
    server-management calls) is refused with 403 and never forwarded.
  * The upstream is fixed at start-up (host name allow-list, http only, no redirects); the request path is
    chosen from the table, never taken from the client, so the client cannot steer the call elsewhere (SSRF).
    With GUARD_HOST_ONLY=1 (default) the upstream must be host.docker.internal, so the guard reaches the host
    and never another machine on the volunteer's LAN (NIST SC-7, AC-4).
  * Bodies: Content-Length required and bounded, strict JSON object, per-route key allow-list (unknown keys are
    refused), model names matched against a strict pattern (and the optional allow-list), `raw`, `template`,
    `modelfile`, `adapters`, `files` and similar are not accepted, options restricted to sampling settings with
    num_predict/num_ctx capped (a request cannot set GPU, thread or memory-mapping options on the host).
  * Headers: only Content-Type and Accept are sent upstream; the client's other headers (cookies, auth,
    forwarded-for, host) are dropped. Upstream status text and headers are not relayed; errors are fixed JSON.
  * Limits: request rate (token bucket), concurrent requests, response size, wall-clock timeout.
  * Operator placement (added 2026-11-15 for CPU eval rounds on the host Ollama, docs/features/cpu-speedups.md):
    GUARD_NUM_GPU (0 to 999; 0 = CPU only) and GUARD_NUM_THREAD (1 to 256) are set by the operator at start-up and
    written into every chat/generate/embed call. The client still cannot set them (they stay off OPTIONS), so a
    container never chooses GPU or thread use on the host; the operator's value always wins.
  * Context per task (added 2026-11-15 for setup.sh --hardware, docs/commands/volunteer-setup.md): GUARD_NUM_CTX
    (2048 to 262144) is written as num_ctx into every chat and generate call, whatever the client sent, so each
    task gets the profile's context and the host Ollama does not reload the model for a different size. It also
    lowers the num_ctx cap to that value. Embedding calls keep their own (smaller) context.
  * Logs: method, route name, status, bytes; never prompts, responses or client-supplied strings (CWE-117, CWE-532).
Dependencies: Python standard library only.
"""
import http.client
import json
import os
import re
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

MODEL_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$")
HOST_RE = re.compile(r"^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$")
KEEP_ALIVE_RE = re.compile(r"^-?\d{1,6}(s|m|h)?$")
ROLES = {"system", "user", "assistant", "tool"}
# Sampling-only options; GPU, thread, mmap and memory options are deliberately absent (they act on the host).
OPTIONS = {"temperature", "top_p", "top_k", "min_p", "seed", "num_predict", "num_ctx", "stop", "repeat_penalty",
           "presence_penalty", "frequency_penalty", "num_keep", "typical_p", "repeat_last_n", "penalize_newline",
           "mirostat", "mirostat_tau", "mirostat_eta"}
ROUTES = {
    ("GET", "/api/tags"): None, ("GET", "/api/version"): None, ("GET", "/api/ps"): None,
    ("POST", "/api/chat"): {"model", "messages", "stream", "options", "tools", "format", "keep_alive", "think"},
    ("POST", "/api/generate"): {"model", "prompt", "system", "suffix", "images", "stream", "options", "format", "keep_alive", "think", "context"},
    ("POST", "/api/embed"): {"model", "input", "truncate", "options", "keep_alive"},
    ("POST", "/api/embeddings"): {"model", "prompt", "options", "keep_alive"},
    ("POST", "/api/show"): {"model", "verbose"},
}
MESSAGE_KEYS = {"role", "content", "images", "tool_calls", "tool_name", "thinking"}


class Refused(Exception):
    """A request the guard will not forward: status and a fixed message (never client text)."""

    def __init__(self, status, message):
        super().__init__(message)
        self.status, self.message = status, message


class Config:
    def __init__(self, env):
        up = env.get("GUARD_UPSTREAM", "http://host.docker.internal:11434")
        m = re.fullmatch(r"http://([A-Za-z0-9.-]{1,253}):(\d{1,5})", up)
        # SECURITY: plain http to one fixed host:port; no path, no credentials, no https redirects (CWE-918).
        if not m or not HOST_RE.match(m.group(1)) or not 0 < int(m.group(2)) < 65536:
            raise ValueError("GUARD_UPSTREAM must look like http://host.docker.internal:11434")
        self.up_host, self.up_port = m.group(1), int(m.group(2))
        # GUARD_HOST_ONLY (default 1): the upstream must be the host itself, named host.docker.internal
        # (Docker Desktop provides the name; on Linux compose maps it to the host gateway). Any other
        # name or address could be a machine on the volunteer's LAN, so the guard refuses to start.
        # The volunteer opts out with 0, for example to name this PC's own LAN address knowingly.
        # SECURITY: deny by default, fail closed at start-up (NIST SC-7, AC-4, CM-7; CWE-918).
        host_only = env.get("GUARD_HOST_ONLY", "1")
        if host_only not in ("0", "1"):
            raise ValueError("GUARD_HOST_ONLY must be 0 or 1")
        self.host_only = host_only == "1"
        if self.host_only and self.up_host.lower() != "host.docker.internal":
            raise ValueError("GUARD_UPSTREAM must name host.docker.internal while GUARD_HOST_ONLY=1 "
                             "(the host only, never the LAN)")
        listen = env.get("GUARD_LISTEN", "0.0.0.0:11434")
        lm = re.fullmatch(r"([0-9.]{7,15}):(\d{1,5})", listen)
        if not lm:
            raise ValueError("GUARD_LISTEN must look like 0.0.0.0:11434")
        self.listen = (lm.group(1), int(lm.group(2)))
        self.models = {x.strip() for x in env.get("GUARD_MODELS", "").split(",") if x.strip()}
        for x in self.models:
            if not MODEL_RE.match(x):
                raise ValueError("GUARD_MODELS has an invalid name")
        self.allow_cloud = env.get("GUARD_ALLOW_CLOUD", "0") == "1"
        num = lambda k, d, lo, hi: min(max(int(env.get(k, d)), lo), hi)  # noqa: E731
        self.max_body = num("GUARD_MAX_BODY", 8 << 20, 1024, 64 << 20)
        self.max_response = num("GUARD_MAX_RESPONSE", 64 << 20, 1024, 1 << 30)
        self.rate = num("GUARD_RATE", 20, 1, 1000)
        self.burst = num("GUARD_BURST", 40, 1, 2000)
        self.max_concurrent = num("GUARD_MAX_CONCURRENT", 8, 1, 64)
        self.max_predict = num("GUARD_MAX_NUM_PREDICT", 8192, 1, 1 << 20)
        self.max_ctx = num("GUARD_MAX_NUM_CTX", 131072, 256, 1 << 22)
        self.timeout = num("GUARD_TIMEOUT_S", 600, 5, 7200)
        # Operator placement options (strict: a malformed value refuses start-up instead of being clamped,
        # so a typo never silently puts a CPU eval round on the GPU). SECURITY: fail closed (CWE-20, NIST CM-6).
        self.forced = {}
        for key, opt, lo, hi in (("GUARD_NUM_GPU", "num_gpu", 0, 999), ("GUARD_NUM_THREAD", "num_thread", 1, 256)):
            raw = env.get(key, "").strip()
            if raw:
                if not raw.isdigit() or not lo <= int(raw) <= hi:
                    raise ValueError(f"{key} must be an integer from {lo} to {hi}")
                self.forced[opt] = int(raw)
        # SECURITY: same strict parsing as the placement options; a typo refuses start-up (CWE-20, NIST CM-6).
        self.num_ctx = None
        raw = env.get("GUARD_NUM_CTX", "").strip()
        if raw:
            if not raw.isdigit() or not 2048 <= int(raw) <= 262144:
                raise ValueError("GUARD_NUM_CTX must be an integer from 2048 to 262144")
            self.num_ctx = int(raw)
            self.max_ctx = min(self.max_ctx, self.num_ctx)


def check_model(cfg, name):
    """A well-formed model name that the optional allow-list and the cloud rule permit."""
    if not isinstance(name, str) or not MODEL_RE.match(name) or ".." in name:
        raise Refused(400, "invalid model name")
    if cfg.models and name not in cfg.models:
        raise Refused(403, "model not allowed")
    if not cfg.allow_cloud and name.endswith("-cloud"):
        raise Refused(403, "cloud models are off")
    return name


def clean_options(cfg, opts):
    """Keep sampling options only, with numbers bounded. Unknown options are dropped, not forwarded."""
    if not isinstance(opts, dict):
        raise Refused(400, "options must be an object")
    out = {}
    for k, v in opts.items():
        if k not in OPTIONS:
            continue
        if k == "stop":
            if not isinstance(v, list) or len(v) > 16 or not all(isinstance(s, str) and len(s) <= 256 for s in v):
                raise Refused(400, "invalid stop")
            out[k] = v
            continue
        if isinstance(v, bool) and k != "penalize_newline":
            raise Refused(400, "invalid option value")
        if k == "penalize_newline":
            out[k] = bool(v)
            continue
        if not isinstance(v, (int, float)) or v != v or abs(v) > 1e9:
            raise Refused(400, "invalid option value")
        if k == "num_predict":
            v = cfg.max_predict if v < 0 or v > cfg.max_predict else int(v)  # -1 (unlimited) becomes the cap
        elif k == "num_ctx":
            v = min(max(int(v), 256), cfg.max_ctx)
        out[k] = v
    if "num_predict" not in out:
        out["num_predict"] = cfg.max_predict
    return out


def clean_messages(msgs):
    if not isinstance(msgs, list) or not msgs or len(msgs) > 4096:
        raise Refused(400, "invalid messages")
    out = []
    for m in msgs:
        if not isinstance(m, dict) or m.get("role") not in ROLES or not isinstance(m.get("content", ""), str):
            raise Refused(400, "invalid message")
        out.append({k: v for k, v in m.items() if k in MESSAGE_KEYS})
    return out


def clean_body(cfg, route, raw):
    """Parse and rewrite a request body for route; raises Refused. Returns the bytes to forward."""
    allowed = ROUTES[route]
    try:
        body = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, ValueError, RecursionError):
        raise Refused(400, "body must be JSON")
    if not isinstance(body, dict):
        raise Refused(400, "body must be a JSON object")
    extra = set(body) - allowed
    if extra:
        # SECURITY: strict key allow-list; the keys are not echoed (CWE-117).
        raise Refused(400, "a field is not accepted by the guard")
    out = dict(body)
    out["model"] = check_model(cfg, body.get("model"))
    if "options" in body:
        out["options"] = clean_options(cfg, body["options"])
    elif route[1] in ("/api/chat", "/api/generate"):
        out["options"] = {"num_predict": cfg.max_predict}
    if cfg.forced and route[1] in ("/api/chat", "/api/generate", "/api/embed", "/api/embeddings"):
        # SECURITY: operator-set placement (num_gpu/num_thread) overrides anything else; the client cannot
        # send these keys (clean_options drops them), so only the operator chooses host resources.
        out["options"] = {**out.get("options", {}), **cfg.forced}
    if cfg.num_ctx and route[1] in ("/api/chat", "/api/generate"):
        # The profile's context per task wins over the client's value (it is never larger than the cap).
        out["options"] = {**out.get("options", {}), "num_ctx": cfg.num_ctx}
    if "messages" in body:
        out["messages"] = clean_messages(body["messages"])
    elif route[1] == "/api/chat":
        raise Refused(400, "messages required")
    if "stream" in body and not isinstance(body["stream"], bool):
        raise Refused(400, "stream must be true or false")
    if "keep_alive" in body:
        ka = body["keep_alive"]
        if isinstance(ka, bool) or not (isinstance(ka, int) and -1 <= ka <= 86400 or isinstance(ka, str) and KEEP_ALIVE_RE.match(ka)):
            raise Refused(400, "invalid keep_alive")
    return json.dumps(out, separators=(",", ":")).encode()


class Bucket:
    """Token bucket: rate tokens per second up to burst."""

    def __init__(self, rate, burst):
        self.rate, self.burst, self.tokens, self.t, self.lock = rate, burst, float(burst), time.monotonic(), threading.Lock()

    def take(self):
        with self.lock:
            now = time.monotonic()
            self.tokens = min(self.burst, self.tokens + (now - self.t) * self.rate)
            self.t = now
            if self.tokens < 1:
                return False
            self.tokens -= 1
            return True


def make_handler(cfg):
    bucket = Bucket(cfg.rate, cfg.burst)
    slots = threading.BoundedSemaphore(cfg.max_concurrent)
    # Status reads (GET /api/tags, /api/ps, /api/version) get their own pool of the same size (added 2026-11-22): on
    # the PC two nodes' status reads, one of which takes about 2.3 s on a host with 54 models, used up the shared 8
    # slots, so chat calls were refused, and chats in turn made status reads fail, which made the nodes report no
    # model. SECURITY: both pools stay bounded (CWE-770); the in-flight total is at most twice GUARD_MAX_CONCURRENT,
    # and only the cheap read-only GETs use the second pool.
    status_slots = threading.BoundedSemaphore(cfg.max_concurrent)

    class H(BaseHTTPRequestHandler):
        server_version = "ollama-guard"
        sys_version = ""
        protocol_version = "HTTP/1.0"  # close-delimited bodies: streaming without chunk framing

        def log_message(self, fmt, *args):  # SECURITY: no client-supplied text in logs (CWE-117)
            pass

        def _send(self, status, data=b"", ctype="application/json"):
            self.send_response(status)
            self.send_header("Content-Type", ctype)
            self.send_header("Cache-Control", "no-store")
            self.send_header("X-Content-Type-Options", "nosniff")
            self.end_headers()
            if data:
                self.wfile.write(data)

        def _refuse(self, e):
            # The reason is one of the guard's own fixed messages (never client text, CWE-117); added 2026-11-21 so a
            # 429 says whether the rate limit or the in-flight limit refused it.
            sys.stderr.write("ollama-guard: refused %s %d (%s)\n" % (self.command, e.status, e.message))
            sys.stderr.flush()
            self._send(e.status, json.dumps({"error": e.message}).encode())

        def _forward(self):
            try:
                path = self.path.split("?", 1)[0]
                route = (self.command, path)
                if route not in ROUTES:
                    raise Refused(403, "blocked by ollama-guard")
                if not bucket.take():
                    raise Refused(429, "rate limit")
                payload = None
                if self.command == "POST":
                    try:
                        n = int(self.headers.get("Content-Length", ""))
                    except ValueError:
                        raise Refused(411, "Content-Length required")
                    if n < 2 or n > cfg.max_body:
                        raise Refused(413, "body size not allowed")
                    payload = clean_body(cfg, route, self.rfile.read(n))
                pool = status_slots if self.command == "GET" else slots
                if not pool.acquire(blocking=False):
                    raise Refused(429, "too many requests in flight")
            except Refused as e:
                return self._refuse(e)
            try:
                conn = http.client.HTTPConnection(cfg.up_host, cfg.up_port, timeout=cfg.timeout)
                # SECURITY: fixed method and path from the table, two fixed headers, no redirects followed.
                conn.request(self.command, path, body=payload, headers={"Content-Type": "application/json", "Accept": "application/json"})
                resp = conn.getresponse()
                ctype = resp.getheader("Content-Type", "").split(";")[0].strip().lower()
                if not 200 <= resp.status < 300 or ctype not in ("application/json", "application/x-ndjson"):
                    resp.read(1024)
                    return self._refuse(Refused(502 if resp.status >= 500 or resp.status < 400 else resp.status, "upstream refused or answered unexpectedly"))
                self.send_response(200)
                self.send_header("Content-Type", ctype)
                self.send_header("Cache-Control", "no-store")
                self.send_header("X-Content-Type-Options", "nosniff")
                self.end_headers()
                sent = 0
                while True:
                    chunk = resp.read1(8192) if hasattr(resp, "read1") else resp.read(8192)
                    if not chunk:
                        break
                    sent += len(chunk)
                    if sent > cfg.max_response:  # SECURITY: bounded response (CWE-770); the cut-off body is invalid JSON on purpose
                        break
                    self.wfile.write(chunk)
                    self.wfile.flush()
                sys.stderr.write("ollama-guard: %s %s ok %d bytes\n" % (self.command, path, sent))
                sys.stderr.flush()
            except (OSError, http.client.HTTPException):
                try:
                    self._send(502, b'{"error":"upstream unreachable"}')
                except OSError:
                    pass
            finally:
                pool.release()

        do_GET = _forward
        do_POST = _forward

        def do_PUT(self):
            self._refuse(Refused(403, "blocked by ollama-guard"))

        do_DELETE = do_PATCH = do_HEAD = do_OPTIONS = do_PUT

    return H


def main():
    try:
        cfg = Config(os.environ)
    except ValueError as e:
        print("ollama-guard: bad configuration:", e, file=sys.stderr)
        return 2
    srv = ThreadingHTTPServer(cfg.listen, make_handler(cfg))
    srv.daemon_threads = True
    print("ollama-guard: listening on %s:%d, upstream %s:%d" % (cfg.listen + (cfg.up_host, cfg.up_port)), flush=True)
    srv.serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
