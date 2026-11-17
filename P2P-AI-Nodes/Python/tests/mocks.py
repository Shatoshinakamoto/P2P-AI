"""In-process mock Ollama and mock gateway used by integration tests."""
import base64
import hashlib
import json
import os
import secrets
import threading
import time
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives import serialization
from p2pnode import crypto


class _Srv:
    """A loopback mock server. close() also ends its request threads, so none outlives the test.

    A request thread still asleep in a slow or hanging answer when the interpreter exits wakes during finalization,
    writes a traceback to stderr and crashes Python on Windows ("_enter_buffered_busy ... daemon threads", PC batch
    rd47). So every wait in a handler is on `closing`, and close() waits (bounded) for the running handlers.
    """

    CLOSE_WAIT_S = 5.0  # longest wait for running handlers in close(); a handler only waits on `closing` or I/O

    def __init__(self, handler_cls):
        self.closing = threading.Event()  # set by close(): every handler wait ends at once
        self.active = 0  # handlers running now
        self.active_lock = threading.Condition()
        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), handler_cls)
        self.httpd.owner = self
        self.url = "http://127.0.0.1:%d" % self.httpd.server_address[1]
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()

    def close(self):
        self.closing.set()
        self.httpd.shutdown()
        self.httpd.server_close()
        with self.active_lock:
            self.active_lock.wait_for(lambda: self.active == 0, timeout=self.CLOSE_WAIT_S)


class _H(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def handle(self):
        """Counts the running handler, so the owner's close() can wait for it (see _Srv)."""
        owner = self.server.owner
        with owner.active_lock:
            owner.active += 1
        try:
            super().handle()
        except (BrokenPipeError, ConnectionResetError, ConnectionAbortedError):
            pass  # the client went away (a node that gave up, or a test that ended); nothing to report
        finally:
            with owner.active_lock:
                owner.active -= 1
                owner.active_lock.notify_all()

    def body(self):
        n = int(self.headers.get("Content-Length") or 0)
        return json.loads(self.rfile.read(n) or b"{}")

    def reply(self, obj, status=200):
        b = json.dumps(obj).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def ndjson(self, objs, delay=0.0):
        try:
            # Inside the try as well: a node that gave up while the mock was still "thinking" (hang) has already
            # closed the connection when the headers are written.
            self.send_response(200)
            self.send_header("Content-Type", "application/x-ndjson")
            self.end_headers()
            for o in objs:
                self.wfile.write(json.dumps(o).encode() + b"\n")
                self.wfile.flush()
                if delay:
                    self.server.owner.closing.wait(delay)  # a slow model, so a job is still running when the test acts
            return True
        except (BrokenPipeError, ConnectionResetError):
            return False  # the node stopped reading early (output-token cap); that is the behaviour under test


class OllamaHandler(_H):
    def do_GET(self):
        s = self.server.owner
        if self.path == "/api/tags":
            self.reply({"models": [{"name": n, "digest": d, "size": s.sizes.get(n, 1000)} for n, d in s.installed.items()]})
        elif self.path == "/api/ps":
            self.reply({"models": [{"name": n, "digest": s.installed[n], "size": 1000, "size_vram": 500} for n in s.loaded]})
        elif self.path == "/api/version":
            self.reply({"version": "mock"})
        else:
            self.reply({}, 404)

    def do_POST(self):
        s, b = self.server.owner, self.body()
        s.requests.append((self.path, b))
        if self.path == "/api/generate":
            if b.get("prompt") == "":
                if b.get("keep_alive") == 0:
                    s.loaded.discard(b["model"]) if hasattr(s.loaded, "discard") else None
                else:
                    s.loaded.add(b["model"])
                return self.reply({"done": True})
            if s.hang:
                s.closing.wait(s.hang)  # Ollama still loading the model: no chunk at all for a while (ends on close)
            words = ("echo:" + b["prompt"]).split(" ")
            return self.ndjson([{"response": w + " ", "done": False} for w in words] + [{"response": "", "done": True, "eval_count": len(words), **s.timings}],
                               s.chunk_delay)
        if self.path == "/api/chat":
            if b.get("tools"):
                return self.ndjson([{"message": {"role": "assistant", "content": "", "tool_calls": [
                    {"function": {"name": b["tools"][0]["function"]["name"], "arguments": {"x": 1}}}]}, "done": False},
                    {"done": True, "eval_count": 1, **s.timings}])
            return self.ndjson([{"message": {"content": "hi "}, "done": False}, {"message": {"content": "there"}, "done": False},
                                {"done": True, "eval_count": 2, **s.timings}])
        if self.path == "/api/show":
            # NODE-SPEC 3.2 "Model metadata": a llama-like record with parts the node must drop (modelfile, template,
            # licence, tokenizer data, a path in details), unless the test set show_reply / show_status.
            if s.show_status:
                return self.reply({"error": "backend failure"}, s.show_status)
            if s.show_reply is not None:
                return self.reply(s.show_reply)
            return self.reply({"modelfile": "FROM /home/user/.ollama/blobs/x", "template": "{{ .Prompt }}",
                               "parameters": "stop x", "license": "text",
                               "details": {"format": "gguf", "family": "llama", "families": ["llama"],
                                           "parameter_size": "1.2B", "quantization_level": "Q8_0", "parent_model": "/tmp/x"},
                               "model_info": {"general.architecture": "llama", "general.parameter_count": 1235814432,
                                              "llama.context_length": 131072, "llama.embedding_length": 2048,
                                              "tokenizer.ggml.tokens": ["a", "b"], "general.basename": "<b>x</b>"},
                               "capabilities": ["completion", "tools", "admin"]})
        if self.path == "/api/embed":
            # NODE-SPEC 3.2 "Embeddings": vector i is [len(input_i), 0.5, -1] padded to dimensions, unless the test set
            # embed_reply / embed_status (an invalid or failing backend).
            if s.embed_status:
                return self.reply({"error": "backend failure"}, s.embed_status)
            if s.embed_reply is not None:
                return self.reply(s.embed_reply)
            dims = b.get("dimensions") or 3
            return self.reply({"embeddings": [[float(len(x)), 0.5, -1.0] + [0.0] * (dims - 3) for x in b["input"]],
                               "prompt_eval_count": len(b["input"])})
        if self.path == "/api/pull":
            if b.get("stream") is True and s.pull_events is not None:
                # NODE-SPEC 4.1: progress objects as Ollama streams them; the model counts as installed only when the
                # whole stream (with "success") was written, as a cancelled Ollama pull installs nothing.
                complete = self.ndjson(s.pull_events, s.pull_delay)
                if complete and {"status": "success"} in s.pull_events:
                    s.installed[b["model"]] = s.pull_digest
                    s.sizes[b["model"]] = s.pull_size
                return
            s.installed[b["model"]] = s.pull_digest
            return self.reply({"status": "success"})
        self.reply({}, 404)

    def do_DELETE(self):
        s, b = self.server.owner, self.body()
        s.requests.append((self.path, b))
        if self.path == "/api/delete" and b.get("model") in s.installed:
            del s.installed[b["model"]]
            return self.reply({})
        self.reply({"error": "model not found"}, 404)


class MockOllama(_Srv):
    def __init__(self, installed=None):
        self.installed = dict(installed or {})
        self.loaded = set()
        self.requests = []
        self.pull_digest = "e" * 64
        self.sizes = {}  # model name -> /api/tags size in bytes (default 1000)
        self.chunk_delay = 0.0  # seconds between /api/generate chunks
        self.hang = 0.0  # seconds before /api/generate answers at all
        self.pull_events = None  # list of /api/pull progress objects for stream:true pulls (None = old one-shot answer)
        self.pull_delay = 0.0  # seconds between pull progress objects
        self.pull_size = 1000  # /api/tags size of a model a streamed pull installs
        self.embed_reply = None  # /api/embed answer to send instead of the default vectors
        self.embed_status = 0  # non-zero: /api/embed answers this HTTP status
        self.show_reply = None  # /api/show answer to send instead of the default record
        self.show_status = 0  # non-zero: /api/show answers this HTTP status
        self.timings = {}  # added to the final /api/generate and /api/chat chunks (Ollama's backend timings; NODE-SPEC 3.3)
        super().__init__(OllamaHandler)


class GatewayHandler(_H):
    def do_GET(self):
        """GET /v1/node/files/{file_id}: the workspace-sync download that run inputs use (session token + grant)."""
        g = self.server.owner
        if not self.path.startswith("/v1/node/files/"):
            return self.reply({}, 404)
        if self.headers.get("Authorization") != "Bearer " + str(g.token):
            return self.reply({}, 401)
        fid = self.path[len("/v1/node/files/"):]
        g.file_requests.append((fid, self.headers.get("X-P2P-Grant")))
        if g.file_status:  # the next answers, e.g. [503, 503] then normal
            status = g.file_status.pop(0)
            self.send_response(status)
            self.send_header("Retry-After", "1")
            self.send_header("Content-Length", "0")
            self.end_headers()
            return None
        if self.headers.get("X-P2P-Grant") != g.file_grant or fid not in g.files:
            return self.reply({}, 403 if fid in g.files else 404)
        data = g.files[fid]
        self.send_response(200)
        self.send_header("Content-Type", "application/octet-stream")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)
        return None

    def do_POST(self):
        g = self.server.owner
        if self.path == "/v1/node/files":
            # A workspace_delta upload (raw bytes, session token + grant + digest + path headers), as the Go gateway
            # takes it: the digest is checked against the body; uploads records (path, grant, data).
            if self.headers.get("Authorization") != "Bearer " + str(g.token):
                return self.reply({}, 401)
            data = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            if hashlib.sha256(data).hexdigest() != self.headers.get("X-Content-SHA256"):
                return self.reply({}, 409)
            g.uploads.append((urllib.parse.unquote(self.headers.get("X-P2P-Path", "")), self.headers.get("X-P2P-Grant"),
                              data))
            return self.reply({"file_id": "%032x" % len(g.uploads)})
        b = self.body()
        p = self.path
        if p == "/v1/node/hello":
            g.sn = secrets.token_bytes(32)
            g.cn = bytes.fromhex(b["client_nonce_hex"])
            g.node_pub = bytes.fromhex(b["identity"]["public_key_hex"])
            return self.reply({"gateway_id": g.gateway_id_reply, "server_nonce_hex": g.sn.hex()})
        if p == "/v1/node/auth":
            ok = crypto.verify_signature(g.node_pub, crypto.auth_bytes(g.cn, g.sn, g.gateway_id), bytes.fromhex(b["signature_hex"]))
            g.auth_ok = ok
            if not ok:
                return self.reply({}, 401)
            g.token = secrets.token_hex(16)
            return self.reply({"session_token": g.token})
        if self.headers.get("Authorization") != "Bearer " + str(g.token):
            return self.reply({}, 401)
        if p == "/v1/node/capabilities":
            g.capabilities = b
            return self.reply({})
        if p == "/v1/node/heartbeat":
            g.heartbeats.append(b)
            # Instant pickup (NODE-SPEC 4, test_instant_pickup.py): with hold set, a heartbeat that asks for
            # wait_ms is answered with held: true after hold_delay, as a gateway that holds heartbeats does. The wait
            # ends at once when the mock closes (closing), so no request thread outlives a test.
            held = g.hold and isinstance(b.get("wait_ms"), int) and b["wait_ms"] > 0
            if held and g.hold_delay > 0:
                g.closing.wait(g.hold_delay)
            cmds, g.queue = g.queue, []
            out = {"commands": cmds}
            if held:
                out["held"] = True
            return self.reply(out)
        if p == "/v1/node/events":
            ev = b["event"]
            if ev.get("type") in ("completed", "error"):
                g.terminal_attempts.setdefault(b["job_id"], 0)
                g.terminal_attempts[b["job_id"]] += 1
                if g.fail_terminal > 0:
                    g.fail_terminal -= 1
                    return self.reply({}, g.fail_status)
            g.events.setdefault(b["job_id"], []).append(ev)
            return self.reply({})
        if p == "/v1/node/command_result":
            g.result_attempts[b["command_id"]] = g.result_attempts.get(b["command_id"], 0) + 1
            if g.fail_results > 0:
                g.fail_results -= 1
                return self.reply({}, g.fail_status)
            g.results[b["command_id"]] = b
            return self.reply({})
        self.reply({}, 404)


class MockGateway(_Srv):
    def __init__(self, gateway_id="gw-1", seed=None):
        self.gateway_id = gateway_id
        self.gateway_id_reply = gateway_id
        self.key = Ed25519PrivateKey.from_private_bytes(seed or bytes(range(100, 132)))
        self.pub = self.key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
        self.token = None
        self.queue, self.heartbeats, self.events, self.results = [], [], {}, {}
        self.capabilities = None
        self.auth_ok = None
        # NODE-SPEC 11 retry tests: answer the next N terminal events / command results with fail_status.
        self.fail_terminal, self.fail_results, self.fail_status = 0, 0, 503
        # Instant pickup: hold heartbeats that carry wait_ms for hold_delay seconds and answer held: true.
        self.hold, self.hold_delay = False, 0.0
        self.terminal_attempts, self.result_attempts = {}, {}
        # Run inputs by reference: file_id -> bytes served to the holder of file_grant; file_status = statuses to
        # answer first (retry tests); file_requests records (file_id, grant) of every download.
        self.files, self.file_grant, self.file_status, self.file_requests = {}, None, [], []
        self.uploads = []  # workspace_delta uploads: (path, grant, data)
        super().__init__(GatewayHandler)

    def envelope(self, cmd, issued=None, expires=None, key=None, nonce=None, gateway_id=None):
        now = int(time.time())
        issued = now if issued is None else issued
        expires = issued + 60 if expires is None else expires
        nonce = nonce or os.urandom(16)
        payload = json.dumps(cmd).encode()
        gid = gateway_id or self.gateway_id
        sig = (key or self.key).sign(crypto.envelope_bytes(gid, issued, expires, nonce, payload))
        return {"payload_b64": base64.b64encode(payload).decode(), "signature_hex": sig.hex(), "gateway_id": gid,
                "issued_at_unix": issued, "expires_at_unix": expires, "nonce_hex": nonce.hex(),
                "command_id": cmd.get("command_id", "")}

    def send(self, cmd, **kw):
        self.queue.append(self.envelope(cmd, **kw))


def wait_for(cond, timeout=10.0):
    end = time.time() + timeout
    while time.time() < end:
        if cond():
            return True
        time.sleep(0.02)
    return False
