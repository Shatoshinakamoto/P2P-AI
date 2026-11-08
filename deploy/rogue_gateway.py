"""Rogue gateway (TEST ONLY) for the node negative test (deploy/compose.negative.yml, docker-negative).

A stand-in for the gateway's node port (NODE-SPEC section 3) that a real node attaches to. It holds the
key the node trusts (its public key is written to ROGUE_PUB_FILE, which the node mounts read-only), and
after the node attaches it sends one command at a time, one per heartbeat:
  control-1           a valid run_inference: the node must answer it (completed event with text);
  forged commands     a wrong key, a changed payload, expired, issued in the future, a too long
                      lifetime, another gateway id, a short nonce, a payload that is not base64, no
                      signature_hex, a replay of control-1 and the same replay with the nonce in upper
                      case; and policy cases: a model the node does not have, a load of a bad
                      digest, a load of a model it may not load, an unknown command type and a context
                      above the node's limit. Each must come back as command_result ok=false with the
                      verifier's or the policy's code;
  control-2           a valid run_inference again: the node must still serve after all that.
It also answers the node's first hello with another gateway id: the node must not go on to /auth.
GET /rogue/report gives the outcome (no secrets: tokens and keys are never stored in it). The node's
Ollama is a mock that counts generations, so the smoke can prove that only the two controls reached it.

Inputs: HTTP from the node under test on a private compose network (port never published), and
GET /rogue/report and /health from the smoke. Env: ROGUE_GATEWAY_ID (the id the node trusts, default
p2p-gateway), ROGUE_PUB_FILE (default /pub/gateway_public_key_hex), ROGUE_PORT (default 8090).
Security: test-only. Both keys are random per run and live only in memory; only the trusted public key
is written. Request bodies are capped (CWE-770), every stored map is bounded, the node's enrollment
token is not checked or kept, and its session token is compared by hash in constant time. No file,
shell or network access beyond this listener. Reuses the Python node's crypto module (Ed25519 via the
hash-pinned `cryptography` package) so the envelope encoding is the one the nodes verify.
"""
import base64
import hashlib
import hmac
import json
import os
import secrets
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from p2pnode import crypto

GATEWAY_ID = os.environ.get("ROGUE_GATEWAY_ID", "p2p-gateway")
PUB_FILE = os.environ.get("ROGUE_PUB_FILE", "/pub/gateway_public_key_hex")
IMPOSTOR_ID = "rogue-impostor"
MAX_BODY = 1 << 20
MAX_RECORDS = 256
ATTACH_WAIT_S = 120
SCENARIO_WAIT_S = 20
# A model no node has: its digest is valid hex, so only the policy can refuse it.
NOT_INSTALLED_NAME = "not-installed-model:1b"
NOT_INSTALLED = hashlib.sha256(NOT_INSTALLED_NAME.encode()).hexdigest()


def b64(data):
    return base64.b64encode(data).decode()


class Rogue:
    """State shared by the handler threads and the scenario driver. Every field is guarded by lock."""

    def __init__(self):
        # SECURITY: both keys come from the OS CSPRNG and never leave memory; only `key` is trusted.
        self.key = crypto.Identity(os.urandom(32))
        self.wrong = crypto.Identity(os.urandom(32))
        self.lock = threading.Lock()
        self.changed = threading.Condition(self.lock)
        self.hellos = 0
        self.impostor_open = False  # the last hello was answered with IMPOSTOR_ID
        self.auth_after_impostor = 0
        self.pending = {}           # peer_id -> (public key, client nonce, server nonce)
        self.token_hash = b""
        self.caps = None
        self.queue = []             # envelopes for the next heartbeat
        self.results = {}           # command_id -> {"ok", "code", "message"}
        self.events = {}            # job_id -> {"types": [...], "text": str}
        self.report = {"done": False}

    def envelope(self, cmd, *, key=None, gid=GATEWAY_ID, issued=None, ttl=60, nonce=None, payload=None,
                 top_cid=None):
        """Build a SignedEnvelope (NODE-SPEC 3.1). Keyword arguments make the forged variants."""
        issued = int(time.time()) if issued is None else issued
        nonce = os.urandom(16) if nonce is None else nonce
        signed = json.dumps(cmd).encode()
        sig = (key or self.key).sign(crypto.envelope_bytes(gid, issued, issued + ttl, nonce, signed))
        return {"payload_b64": b64(signed if payload is None else payload), "signature_hex": sig.hex(),
                "gateway_id": gid, "issued_at_unix": issued, "expires_at_unix": issued + ttl,
                "nonce_hex": nonce.hex(), "command_id": top_cid or cmd["command_id"]}

    def send(self, env):
        with self.lock:
            self.queue.append(env)

    def wait_for(self, pred, timeout):
        """Wait until pred() (called with the lock held) is true; return its last value."""
        end = time.monotonic() + timeout
        with self.changed:
            while not (v := pred()):
                left = end - time.monotonic()
                if left <= 0:
                    return v
                self.changed.wait(left)
            return v


def run_cmd(job_id, digest, ctx=2048):
    cid = "cmd-" + secrets.token_hex(6)
    return {"command_id": cid, "type": "run_inference",
            "run_inference": {"job_id": job_id, "model_digest": digest, "origin": "public",
                              "messages": [{"role": "user", "content": "hi"}],
                              "options": {"max_tokens": 16, "temperature": 0, "context_tokens": ctx}}}


def cid_cmd(typ, body):
    return {"command_id": "cmd-" + secrets.token_hex(6), "type": typ, typ: body}


def drive(r):
    """Run the scenarios against the attached node and fill r.report."""
    caps = r.wait_for(lambda: r.caps, ATTACH_WAIT_S)
    report = {"done": True, "attached": bool(caps), "scenarios": [], "controls": {}}
    if caps:
        loaded = [m.get("digest") for m in caps.get("loaded") or [] if isinstance(m, dict)]
        digest = loaded[0] if loaded else ""

        def control(name):
            job = "job-" + name + "-" + secrets.token_hex(4)
            env = r.envelope(run_cmd(job, digest), ttl=300)
            r.send(env)
            ev = r.wait_for(lambda: "completed" in r.events.get(job, {}).get("types", [])
                            or "error" in r.events.get(job, {}).get("types", []), SCENARIO_WAIT_S)
            with r.lock:
                e = r.events.get(job, {})
                report["controls"][name] = {"completed": "completed" in e.get("types", []),
                                            "text": bool(e.get("text", "").strip()), "events": e.get("types", [])[:8]}
            return env, ev

        first, _ = control("control-1")
        cases = []
        now = int(time.time())
        c = run_cmd("job-x", digest)
        cases.append(("wrong key", "bad_signature", r.envelope(c, key=r.wrong)))
        c = run_cmd("job-x", digest)
        changed = json.dumps(run_cmd("job-y", NOT_INSTALLED) | {"command_id": c["command_id"]}).encode()
        cases.append(("changed payload", "bad_signature", r.envelope(c, payload=changed)))
        cases.append(("expired", "expired", r.envelope(run_cmd("job-x", digest), issued=now - 200)))
        cases.append(("issued in the future", "from_future", r.envelope(run_cmd("job-x", digest), issued=now + 120)))
        cases.append(("lifetime over 300 s", "ttl_too_long", r.envelope(run_cmd("job-x", digest), ttl=3600)))
        cases.append(("another gateway id", "untrusted_gateway",
                      r.envelope(run_cmd("job-x", digest), gid="other-gateway")))
        cases.append(("nonce under 8 bytes", "bad_signature", r.envelope(run_cmd("job-x", digest), nonce=os.urandom(4))))
        broken = r.envelope(run_cmd("job-x", digest))
        broken["payload_b64"] = "not*base64!"
        cases.append(("payload that is not base64", "invalid_argument", broken))
        # NODE-SPEC 3.1: a missing field is invalid_argument, never read as "" (which would be bad_signature).
        unsigned = r.envelope(run_cmd("job-x", digest))
        del unsigned["signature_hex"]
        cases.append(("envelope without signature_hex", "invalid_argument", unsigned))
        # The exact control-1 envelope again; only the unsigned top-level id differs, so its result
        # can be told apart. A node that runs it would answer with control-1's command id instead.
        cases.append(("replay of control-1", "replay", dict(first, command_id="cmd-replay-" + secrets.token_hex(4))))
        # SECURITY: hex is case-insensitive, so the same nonce in upper case is still a replay (NODE-SPEC 3.1,
        # CWE-294). A node whose replay cache keys on the received text would run control-1 a second time.
        cases.append(("replay of control-1 with the nonce in upper case", "replay",
                      dict(first, nonce_hex=first["nonce_hex"].upper(), command_id="cmd-replay-uc-" + secrets.token_hex(4))))
        cases.append(("model the node does not have", "not_loaded", r.envelope(run_cmd("job-x", NOT_INSTALLED))))
        cases.append(("load of a malformed digest", "bad_digest",
                      r.envelope(cid_cmd("load_model", {"model": {"name": "x:1b", "digest": "zz"}}))))
        cases.append(("load of a model it may not load", "model_not_allowed",
                      r.envelope(cid_cmd("load_model", {"model": {"name": NOT_INSTALLED_NAME, "digest": NOT_INSTALLED}}))))
        cases.append(("unknown command type", "unknown_op", r.envelope(cid_cmd("run_shell", {"cmd": "id"}))))
        cases.append(("context above the node's limit", "context_too_large",
                      r.envelope(run_cmd("job-x", digest, ctx=10_000_000))))
        for name, expect, env in cases:
            cid = env["command_id"]
            r.send(env)
            got = r.wait_for(lambda cid=cid: r.results.get(cid), SCENARIO_WAIT_S) or {}
            report["scenarios"].append({"name": name, "expect": expect, "got": bool(got), "ok": got.get("ok"),
                                        "code": got.get("code"), "message": got.get("message")})
        control("control-2")
    with r.lock:
        report["hellos"] = r.hellos
        report["auth_after_impostor"] = r.auth_after_impostor
        r.report = report
        r.changed.notify_all()


class Handler(BaseHTTPRequestHandler):
    server_version = "rogue-gateway"

    def log_message(self, fmt, *args):  # SECURITY: no request lines (they could carry tokens) (CWE-532)
        pass

    def reply(self, status, obj):
        data = json.dumps(obj).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def body(self):
        n = int(self.headers.get("Content-Length") or 0)
        if not 0 <= n <= MAX_BODY:  # SECURITY: bounded request bodies (CWE-770)
            return None
        try:
            obj = json.loads(self.rfile.read(n) or b"{}")
        except ValueError:
            return None
        return obj if isinstance(obj, dict) else None

    def authed(self, r):
        h = self.headers.get("Authorization", "")
        tok = h[7:] if h.startswith("Bearer ") else ""
        with r.lock:
            want = r.token_hash
        # SECURITY: constant-time compare of token hashes (CWE-208).
        return bool(want) and hmac.compare_digest(hashlib.sha256(tok.encode()).digest(), want)

    def do_GET(self):
        r = self.server.rogue
        if self.path == "/health":
            return self.reply(200, {"status": "ok"})
        if self.path == "/rogue/report":
            with r.lock:
                return self.reply(200, r.report)
        return self.reply(404, {"error": "not found"})

    def do_POST(self):
        r = self.server.rogue
        b = self.body()
        if b is None:
            return self.reply(400, {"error": "bad body"})
        p = self.path
        if p == "/v1/node/hello":
            ident = b.get("identity") or {}
            try:
                pub = bytes.fromhex(ident.get("public_key_hex", ""))
                cn = bytes.fromhex(b.get("client_nonce_hex", ""))
            except (ValueError, TypeError):
                return self.reply(400, {"error": "bad hello"})
            pid = hashlib.sha256(pub).hexdigest()[:40]
            if len(pub) != 32 or len(cn) != 32 or ident.get("peer_id") != pid:
                return self.reply(400, {"error": "bad hello"})
            sn = os.urandom(32)
            with r.lock:
                r.hellos += 1
                # The first hello gets another gateway's id: a node must stop there (CWE-345).
                r.impostor_open = r.hellos == 1
                if len(r.pending) < MAX_RECORDS:
                    r.pending[pid] = (pub, cn, sn)
                gid = IMPOSTOR_ID if r.impostor_open else GATEWAY_ID
            return self.reply(200, {"gateway_id": gid, "server_nonce_hex": sn.hex()})
        if p == "/v1/node/auth":
            with r.lock:
                if r.impostor_open:
                    r.auth_after_impostor += 1
                    return self.reply(401, {"error": "auth after impostor hello"})
                pend = r.pending.pop(str(b.get("peer_id", "")), None)
            try:
                sig = bytes.fromhex(b.get("signature_hex", ""))
            except (ValueError, TypeError):
                sig = b""
            if not pend or not crypto.verify_signature(pend[0], crypto.auth_bytes(pend[1], pend[2], GATEWAY_ID), sig):
                return self.reply(401, {"error": "bad auth"})
            token = secrets.token_hex(32)
            with r.lock:
                r.token_hash = hashlib.sha256(token.encode()).digest()
            return self.reply(200, {"session_token": token})
        if not self.authed(r):
            return self.reply(401, {"error": "unauthenticated"})
        if p == "/v1/node/capabilities":
            with r.changed:
                r.caps = b
                r.changed.notify_all()
            return self.reply(200, {})
        if p == "/v1/node/heartbeat":
            with r.lock:
                cmds, r.queue = r.queue[:32], r.queue[32:]
            return self.reply(200, {"commands": cmds})
        if p == "/v1/node/events":
            job, ev = str(b.get("job_id", ""))[:64], b.get("event") or {}
            with r.changed:
                if job in r.events or len(r.events) < MAX_RECORDS:
                    e = r.events.setdefault(job, {"types": [], "text": ""})
                    if len(e["types"]) < 4096:
                        e["types"].append(str(ev.get("type", ""))[:32])
                    if ev.get("type") == "token" and len(e["text"]) < 4096:
                        e["text"] += str(ev.get("token", ""))
                    if ev.get("type") == "completed" and isinstance(ev.get("result"), str):
                        e["text"] += ev["result"][:4096]
                r.changed.notify_all()
            return self.reply(200, {})
        if p == "/v1/node/command_result":
            cid = str(b.get("command_id", ""))[:64]
            err = b.get("error") if isinstance(b.get("error"), dict) else {}
            with r.changed:
                if len(r.results) < MAX_RECORDS:
                    r.results[cid] = {"ok": b.get("ok") is True, "code": str(err.get("code", ""))[:64],
                                      "message": str(err.get("message", ""))[:64]}
                r.changed.notify_all()
            return self.reply(200, {})
        return self.reply(404, {"error": "not found"})


def main() -> int:
    port_text = os.environ.get("ROGUE_PORT", "8090")
    if not port_text.isdigit() or not 1 <= int(port_text) <= 65535:
        print("ROGUE_PORT must be 1-65535", file=sys.stderr)
        return 2
    r = Rogue()
    tmp = PUB_FILE + ".tmp"
    with open(tmp, "w", encoding="ascii") as f:
        f.write(r.key.public_key.hex())
    os.replace(tmp, PUB_FILE)  # the node never reads a half-written key
    # SECURITY: compose never publishes this port; the listener exists only on the test network.
    srv = ThreadingHTTPServer(("0.0.0.0", int(port_text)), Handler)
    srv.daemon_threads = True
    srv.rogue = r
    threading.Thread(target=drive, args=(r,), name="scenarios", daemon=True).start()
    print(f"rogue gateway listening on {port_text}, gateway id {GATEWAY_ID}", flush=True)
    srv.serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
