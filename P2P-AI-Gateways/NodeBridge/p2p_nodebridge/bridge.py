"""Node bridge: speaks NODE-SPEC (P2P-AI-Nodes/spec/NODE-SPEC.md) to nodes and SPEC.md (gateway) to a gateway.

Why: the four gateways (Go/Rust/Python/TS) enroll nodes via POST /v1/nodes/register and call an inbound
Ollama-style endpoint (`<endpoint>/api/chat`) with an HMAC signature, while the five node implementations are
outbound-only (hello/auth/capabilities/heartbeat) and execute Ed25519-signed commands. The bridge sits between:

  node --(NODE-SPEC, outbound)--> bridge --(register/heartbeat)--> gateway
  gateway --(POST /n/<peer>/api/chat, HMAC)--> bridge --(signed run_inference in heartbeat reply)--> node
  node --(events)--> bridge --(Ollama NDJSON/JSON)--> gateway

Trust boundaries / controls (CWE refs):
* nodes are untrusted: identity is an Ed25519 key proven by signature over a fresh nonce pair (CWE-287); optional
  peer allow-list; session tokens are random 256-bit values; bounded node/session counts (CWE-770).
* gateway->bridge calls are authenticated with the gateway HMAC (SPEC section 7) when BRIDGE_SIGNING_KEY is set, with
  timestamp window and nonce replay cache (CWE-294). Without a key the bridge refuses non-loopback binds.
* commands to nodes are Ed25519-signed envelopes with a 60 s TTL; tools are never executed here (CWE-78/94).
* the gateway enrollment token lives only in this process' environment (CWE-798).
"""
from __future__ import annotations

import asyncio
import base64
import hashlib
import hmac
import json
import logging
import math
import os
import re
import secrets
import struct
import time
import zlib
from collections import OrderedDict, deque
from dataclasses import dataclass, field
from typing import Any, Dict, List, Optional

import aiohttp
from aiohttp import web
from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey

log = logging.getLogger("p2p-nodebridge")
AUTH_TAG, CMD_TAG = b"P2PNODE-AUTH-V1", b"P2PNODE-CMD-V1"
GB = 2**30
NAME_BAD = re.compile(r"[^\w .@-]")


class ConfigError(ValueError):
    pass


@dataclass
class Config:
    listen: str = "127.0.0.1:8090"
    gateway_url: str = ""
    enroll_token: str = ""
    gateway_id: str = "p2p-gateway"
    key_file: str = "bridge.key"
    endpoint_base: str = ""
    signing_key: str = ""
    allowed_peers: List[str] = field(default_factory=list)
    max_nodes: int = 1024
    job_timeout_s: float = 300.0
    model_digests: Dict[str, str] = field(default_factory=dict)
    # Operator-declared overrides keyed by the node's node_name: {"kind": gpu|cpu|distributed, "vram_gb": float}.
    # Lets one bridge place nodes in tiers / the 4th (distributed) cluster when hardware cannot be probed.
    node_profiles: Dict[str, Dict[str, Any]] = field(default_factory=dict)
    audit_size: int = 256

    @staticmethod
    def from_env(env=None) -> "Config":
        e = os.environ if env is None else env
        g = lambda k, d="": e.get("BRIDGE_" + k, d)
        c = Config(listen=g("LISTEN", "127.0.0.1:8090"), gateway_url=g("GATEWAY_URL").rstrip("/"),
                   enroll_token=g("ENROLL_TOKEN"), gateway_id=g("GATEWAY_ID", "p2p-gateway"),
                   key_file=g("KEY_FILE", "bridge.key"), signing_key=g("SIGNING_KEY"),
                   allowed_peers=[p for p in g("ALLOWED_PEERS").split(",") if p],
                   max_nodes=int(g("MAX_NODES", "1024")), job_timeout_s=float(g("JOB_TIMEOUT_S", "300")))
        digs = g("MODEL_DIGESTS")
        if digs:
            c.model_digests = {str(k): str(v).lower() for k, v in json.loads(digs).items()}
        profs = g("NODE_PROFILES")
        if profs:
            raw_profs = json.loads(profs)
            for nm, pr in raw_profs.items():
                if not isinstance(pr, dict) or pr.get("kind", "gpu") not in ("gpu", "cpu", "distributed"):
                    raise ConfigError("BRIDGE_NODE_PROFILES: kind must be gpu|cpu|distributed")
                c.node_profiles[str(nm)] = {"kind": pr.get("kind", "gpu"), "vram_gb": float(pr.get("vram_gb", 0))}
        host, _, port = c.listen.rpartition(":")
        c.endpoint_base = g("ENDPOINT_BASE", f"http://{host or '127.0.0.1'}:{port}").rstrip("/")
        if not c.gateway_url.startswith(("http://", "https://")):
            raise ConfigError("BRIDGE_GATEWAY_URL must be http(s)")
        if len(c.enroll_token) < 16:
            raise ConfigError("BRIDGE_ENROLL_TOKEN (>=16 chars) is required")
        if not c.signing_key and host not in ("127.0.0.1", "localhost", "::1"):
            raise ConfigError("BRIDGE_SIGNING_KEY is required unless bound to loopback")
        return c


class Identity:
    """Bridge (gateway-side) Ed25519 identity used to sign commands."""

    def __init__(self, seed: bytes):
        self.key = Ed25519PrivateKey.from_private_bytes(seed)
        self.public = self.key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)

    @staticmethod
    def load_or_create(path: str) -> "Identity":
        if os.path.exists(path):
            return Identity(bytes.fromhex(open(path).read().strip()))
        seed = os.urandom(32)
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)  # SECURITY: owner-only key file
        with os.fdopen(fd, "w") as f:
            f.write(seed.hex())
        return Identity(seed)


def auth_bytes(cn: bytes, sn: bytes, gateway_id: str) -> bytes:
    return AUTH_TAG + cn + sn + gateway_id.encode()


def envelope_bytes(gid: str, issued: int, expires: int, nonce: bytes, payload: bytes) -> bytes:
    g = gid.encode()
    return CMD_TAG + struct.pack(">H", len(g)) + g + struct.pack(">qq", issued, expires) + \
        struct.pack(">H", len(nonce)) + nonce + payload


def verify_ed25519(pub: bytes, msg: bytes, sig: bytes) -> bool:
    try:
        Ed25519PublicKey.from_public_bytes(pub).verify(sig, msg)
        return True
    except (InvalidSignature, ValueError):
        return False


@dataclass
class Peer:
    peer_id: str
    pub: bytes
    token: str
    caps: Dict[str, Any] = field(default_factory=dict)
    loaded: Dict[str, str] = field(default_factory=dict)  # model name -> digest
    queue: List[dict] = field(default_factory=list)
    results: Dict[str, asyncio.Future] = field(default_factory=dict)
    jobs: Dict[str, asyncio.Queue] = field(default_factory=dict)
    gw_id: str = ""
    gw_token: str = ""
    active: int = 0
    last_seen: float = 0.0
    node_name: str = ""


class Bridge:
    def __init__(self, cfg: Config, ident: Identity):
        self.cfg, self.ident = cfg, ident
        self.pending: "OrderedDict[str, tuple]" = OrderedDict()
        self.peers: Dict[str, Peer] = {}
        self.sessions: Dict[str, Peer] = {}
        self.seen_nonce: "OrderedDict[str, float]" = OrderedDict()
        self.session: Optional[aiohttp.ClientSession] = None
        self.audit: "deque[dict]" = deque(maxlen=cfg.audit_size)

    # ---------------------------------------------------------------- app
    def app(self) -> web.Application:
        a = web.Application(client_max_size=8 * 1024 * 1024)
        a.add_routes([
            web.get("/health", self.health),
            web.post("/v1/node/hello", self.hello), web.post("/v1/node/auth", self.auth),
            web.post("/v1/node/capabilities", self.capabilities), web.post("/v1/node/heartbeat", self.heartbeat),
            web.post("/v1/node/events", self.events), web.post("/v1/node/command_result", self.command_result),
            web.post("/n/{peer}/api/chat", self.chat),
            web.get("/v1/bridge/requests", self.audit_log),
        ])
        a.on_startup.append(self._start)
        a.on_cleanup.append(self._stop)
        return a

    async def _start(self, _):
        self.session = aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=30))

    async def _stop(self, _):
        if self.session:
            await self.session.close()

    @staticmethod
    def err(status: int, msg: str) -> web.Response:
        return web.json_response({"error": msg}, status=status)

    async def health(self, request):
        return web.json_response({"status": "ok", "nodes": len(self.peers)})

    # ---------------------------------------------------------------- node-facing protocol
    async def hello(self, request):
        try:
            b = await request.json()
            ident = b["identity"]
            pub = bytes.fromhex(ident["public_key_hex"])
            cn = bytes.fromhex(b["client_nonce_hex"])
            if b.get("protocol_version") != 1 or ident.get("key_algorithm") != "ed25519" or len(pub) != 32 or len(cn) != 32:
                raise ValueError
        except (ValueError, KeyError, TypeError):
            return self.err(400, "invalid hello")
        pid = hashlib.sha256(pub).hexdigest()[:40]
        if ident.get("peer_id") != pid:
            return self.err(400, "peer_id mismatch")
        if self.cfg.allowed_peers and pid not in self.cfg.allowed_peers:
            log.warning("hello from peer outside allow-list: %s", pid)
            return self.err(403, "peer not allowed")  # SECURITY: operator allow-list (CWE-284)
        if pid not in self.peers and len(self.peers) >= self.cfg.max_nodes:
            return self.err(503, "node capacity reached")
        sn = secrets.token_bytes(32)
        self.pending[pid] = (cn, sn, pub, time.monotonic())
        while len(self.pending) > 4096:
            self.pending.popitem(last=False)
        return web.json_response({"gateway_id": self.cfg.gateway_id, "server_nonce_hex": sn.hex()})

    async def auth(self, request):
        try:
            b = await request.json()
            pid, sig = b["peer_id"], bytes.fromhex(b["signature_hex"])
        except (ValueError, KeyError, TypeError):
            return self.err(400, "invalid auth")
        p = self.pending.pop(pid, None)
        if not p or time.monotonic() - p[3] > 60:
            return self.err(401, "no pending hello")
        cn, sn, pub, _ = p
        if not verify_ed25519(pub, auth_bytes(cn, sn, self.cfg.gateway_id), sig):
            log.warning("bad node auth signature peer=%s", pid)
            return self.err(401, "bad signature")
        old = self.peers.get(pid)
        if old:
            self.sessions.pop(old.token, None)
        peer = Peer(pid, pub, secrets.token_hex(32), last_seen=time.monotonic())
        if old:
            peer.gw_id, peer.gw_token = old.gw_id, old.gw_token
        self.peers[pid] = peer
        self.sessions[peer.token] = peer
        return web.json_response({"session_token": peer.token})

    def peer_of(self, request) -> Optional[Peer]:
        h = request.headers.get("Authorization", "")
        return self.sessions.get(h[7:]) if h.startswith("Bearer ") else None

    async def capabilities(self, request):
        p = self.peer_of(request)
        if not p:
            return self.err(401, "unauthenticated")
        try:
            caps = await request.json()
            if not isinstance(caps, dict) or caps.get("peer_id") != p.peer_id:
                raise ValueError
        except ValueError:
            return self.err(400, "invalid capabilities")
        p.caps = caps
        self._set_loaded(p, caps.get("loaded"))
        await self.gw_sync(p, register=True)
        return web.json_response({})

    @staticmethod
    def _set_loaded(p: Peer, loaded: Any) -> None:
        if isinstance(loaded, list):
            p.loaded = {str(m["name"]): str(m["digest"]).lower() for m in loaded if isinstance(m, dict) and m.get("name") and m.get("digest")}

    async def heartbeat(self, request):
        p = self.peer_of(request)
        if not p:
            return self.err(401, "unauthenticated")
        try:
            st = (await request.json()).get("status") or {}
        except ValueError:
            return self.err(400, "invalid heartbeat")
        p.last_seen = time.monotonic()
        p.active = int(st.get("active_jobs") or 0)
        self._set_loaded(p, st.get("loaded"))
        await self.gw_sync(p, register=not p.gw_token)
        cmds, p.queue = p.queue[:32], p.queue[32:]
        return web.json_response({"commands": cmds})

    async def events(self, request):
        p = self.peer_of(request)
        if not p:
            return self.err(401, "unauthenticated")
        try:
            b = await request.json()
            q = p.jobs.get(str(b["job_id"]))
            if q is not None:
                q.put_nowait(b["event"])
        except (ValueError, KeyError, TypeError):
            return self.err(400, "invalid event")
        return web.json_response({})

    async def command_result(self, request):
        p = self.peer_of(request)
        if not p:
            return self.err(401, "unauthenticated")
        try:
            b = await request.json()
            fut = p.results.get(str(b["command_id"]))
            if fut and not fut.done():
                fut.set_result(b)
            if b.get("capabilities"):
                self._set_loaded(p, b["capabilities"].get("loaded"))
        except (ValueError, KeyError, TypeError):
            return self.err(400, "invalid result")
        return web.json_response({})

    # ---------------------------------------------------------------- gateway-facing registration
    async def gw_sync(self, p: Peer, register: bool) -> None:
        """Register with / heartbeat the real gateway on behalf of the node. Failures are logged, never fatal."""
        assert self.session
        models = sorted(p.loaded)
        try:
            if not register and p.gw_token:
                async with self.session.post(self.cfg.gateway_url + "/v1/nodes/heartbeat", json={"load": p.active, "models": models},
                                             headers={"Authorization": "Bearer " + p.gw_token}) as r:
                    if r.status == 200:
                        return
                    p.gw_token = ""
            devices = p.caps.get("devices") or []
            vram = max([float(d.get("vram_total_bytes", 0)) for d in devices if isinstance(d, dict)] or [0.0]) / GB
            node_name = str(p.caps.get("node_name") or "node")
            name = NAME_BAD.sub("_", f"{node_name}-{p.peer_id[:6]}")[:64]
            kind = "gpu" if vram > 0 else "cpu"
            prof = self.cfg.node_profiles.get(node_name)
            if prof:
                kind, vram = prof["kind"], prof["vram_gb"]
            p.node_name = node_name
            # Vendor-neutral accelerator metadata of the largest device (informational; tiering uses vram_gb only).
            best = max((d for d in devices if isinstance(d, dict)), key=lambda d: float(d.get("vram_total_bytes", 0)), default=None)
            accel = {"vendor": str(best.get("vendor", ""))[:32], "backend": str(best.get("backend", ""))[:16],
                     "name": str(best.get("model", ""))[:64], "driver": str(best.get("driver", ""))[:64]} if best else {}
            body = {"name": name, "kind": kind, "vram_gb": round(vram, 2), "accelerator": accel,
                    "ram_gb": round(float(p.caps.get("system_ram_bytes", 0)) / GB, 2), "cpu_cores": int(p.caps.get("cpu_cores", 0)),
                    "endpoint": f"{self.cfg.endpoint_base}/n/{p.peer_id}", "models": models, "accepts_gzip": True}
            async with self.session.post(self.cfg.gateway_url + "/v1/nodes/register", json=body,
                                         headers={"Authorization": "Bearer " + self.cfg.enroll_token}) as r:
                if r.status == 201:
                    j = await r.json()
                    p.gw_id, p.gw_token = j["node_id"], j["node_token"]
                    log.info("registered node %s with gateway as %s (cluster=%s)", p.peer_id, name, j.get("cluster"))
                else:
                    log.warning("gateway registration refused: HTTP %s", r.status)
        except (aiohttp.ClientError, asyncio.TimeoutError, KeyError, ValueError) as e:
            log.warning("gateway sync failed: %s", type(e).__name__)

    # ---------------------------------------------------------------- gateway -> node inference
    def verify_gateway(self, request, raw: bytes) -> bool:
        if not self.cfg.signing_key:
            return True
        h = request.headers
        try:
            ts, nonce, sig = h["X-P2P-Timestamp"], h["X-P2P-Nonce"], h["X-P2P-Signature"]
            if abs(time.time() - int(ts)) > 60 or not re.fullmatch(r"[0-9a-f]{8,64}", nonce):
                return False
        except (KeyError, ValueError):
            return False
        mac = hmac.new(self.cfg.signing_key.encode(), f"{ts}.{nonce}.{hashlib.sha256(raw).hexdigest()}".encode(), hashlib.sha256).hexdigest()
        if not hmac.compare_digest(mac, sig) or nonce in self.seen_nonce:  # SECURITY: constant-time + replay cache (CWE-294)
            return False
        self.seen_nonce[nonce] = time.monotonic()
        while len(self.seen_nonce) > 8192:
            self.seen_nonce.popitem(last=False)
        return True

    def sign(self, cmd: dict) -> dict:
        now = int(time.time())
        nonce = os.urandom(16)
        payload = json.dumps(cmd).encode()
        sig = self.ident.key.sign(envelope_bytes(self.cfg.gateway_id, now, now + 60, nonce, payload))
        return {"payload_b64": base64.b64encode(payload).decode(), "signature_hex": sig.hex(), "gateway_id": self.cfg.gateway_id,
                "issued_at_unix": now, "expires_at_unix": now + 60, "nonce_hex": nonce.hex(), "command_id": cmd["command_id"]}

    async def command(self, p: Peer, ctype: str, body: dict, timeout: float = 30.0) -> dict:
        cid = secrets.token_hex(8)
        fut = asyncio.get_running_loop().create_future()
        p.results[cid] = fut
        p.queue.append(self.sign({"command_id": cid, "type": ctype, ctype: body}))
        try:
            return await asyncio.wait_for(fut, timeout)
        finally:
            p.results.pop(cid, None)

    def digest_for(self, p: Peer, model: str) -> Optional[str]:
        for cand in (model, model + ":latest", model.removesuffix(":latest")):
            if cand in p.loaded:
                return p.loaded[cand]
        return None

    async def audit_log(self, request):
        """Content-free record of requests handled (tier routing / compression evidence). Enroll-token protected."""
        tok = request.headers.get("Authorization", "").removeprefix("Bearer ").strip()
        # SECURITY: constant-time compare (CWE-208); metadata only, never prompt text (CWE-532)
        if not tok or not hmac.compare_digest(tok.encode(), self.cfg.enroll_token.encode()):
            return self.err(401, "unauthorized")
        return web.json_response({"requests": list(self.audit)})

    @staticmethod
    def _gunzip(data: bytes, limit: int = 8 * 1024 * 1024) -> bytes:
        # SECURITY: bounded decompression prevents zip-bomb memory exhaustion (CWE-409)
        d = zlib.decompressobj(16 + zlib.MAX_WBITS)
        out = d.decompress(data, limit + 1)
        if len(out) > limit or d.unconsumed_tail:
            raise ValueError("decompressed body too large")
        return out

    async def chat(self, request):
        wire_len = request.content_length or 0
        wire = await request.read()
        raw = wire
        try:
            # aiohttp may already have inflated the body (auto_decompress); only inflate if still gzip-framed
            if request.headers.get("Content-Encoding", "").lower() == "gzip" and wire[:2] == b"\x1f\x8b":
                raw = self._gunzip(wire)
        except (ValueError, zlib.error):
            return self.err(400, "invalid gzip body")
        # the gateway signs the uncompressed body
        if not self.verify_gateway(request, raw):
            return self.err(401, "bad gateway signature")
        p = self.peers.get(request.match_info["peer"])
        if not p or time.monotonic() - p.last_seen > 30:
            return self.err(503, "node offline")
        try:
            b = json.loads(raw)
            model, msgs = str(b["model"]), b["messages"]
        except (ValueError, KeyError, TypeError):
            return self.err(400, "invalid request")
        first = str(msgs[0].get("content", "")) if msgs and isinstance(msgs[0], dict) else ""
        last_user = next((str(m.get("content", "")) for m in reversed(msgs) if isinstance(m, dict) and m.get("role") == "user"), "")
        self.audit.append({
            "t": round(time.time(), 3), "node": p.node_name, "model": model, "messages": len(msgs),
            "chars": sum(len(str(m.get("content", ""))) for m in msgs if isinstance(m, dict)),
            "lower_tier_prompt": first.startswith("You are a lower-tier assistant"),
            "has_untrusted_notes": first.startswith("Untrusted notes from lower-tier helpers"),
            "notes_chars": len(first) if first.startswith("Untrusted notes") else 0,
            "last_user_chars": len(last_user), "last_user_sha256": hashlib.sha256(last_user.encode()).hexdigest(),
            "wire_bytes": wire_len or len(wire), "raw_bytes": len(raw), "gzip": request.headers.get("Content-Encoding", "").lower() == "gzip",
            "num_predict": (b.get("options") or {}).get("num_predict")})
        digest = self.digest_for(p, model)
        if not digest and self.cfg.model_digests.get(model):
            r = await self.command(p, "load_model", {"model": {"name": model, "digest": self.cfg.model_digests[model]}}, 120)
            digest = self.digest_for(p, model) if r.get("ok") else None
        if not digest:
            return self.err(503, "model not loaded on node")
        job_id = secrets.token_hex(8)
        q: asyncio.Queue = asyncio.Queue(maxsize=4096)
        p.jobs[job_id] = q
        opts = b.get("options") or {}
        run = {"job_id": job_id, "model_digest": digest, "messages": msgs, "origin": "public",
               "options": {k: v for k, v in (("max_tokens", opts.get("num_predict")), ("temperature", opts.get("temperature")),
                                             ("context_tokens", opts.get("num_ctx"))) if v is not None}}
        if b.get("tools"):
            run["tools"] = b["tools"]
        stream = bool(b.get("stream"))
        try:
            res = await self.command(p, "run_inference", run, self.cfg.job_timeout_s)
            if not res.get("ok"):
                return self.err(503, "node rejected job: " + str((res.get("error") or {}).get("code", "error")))
            return await self.collect(request, q, model, stream, msgs, p, job_id)
        except asyncio.TimeoutError:
            return self.err(503, "node timeout")
        finally:
            p.jobs.pop(job_id, None)

    async def collect(self, request, q, model, stream, msgs, p, job_id):
        deadline = time.monotonic() + self.cfg.job_timeout_s
        text: List[str] = []
        calls: List[dict] = []
        resp: Optional[web.StreamResponse] = None
        prompt_tokens = max(1, math.ceil(sum(len(str(m.get("content", ""))) for m in msgs if isinstance(m, dict)) / 4))
        done_ok = False

        def chunk(content="", tool_calls=None, done=False, extra=None):
            m: Dict[str, Any] = {"role": "assistant", "content": content}
            if tool_calls:
                m["tool_calls"] = tool_calls
            o = {"model": model, "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "message": m, "done": done}
            o.update(extra or {})
            return o

        try:
            while True:
                try:
                    ev = await asyncio.wait_for(q.get(), max(0.1, deadline - time.monotonic()))
                except asyncio.TimeoutError:
                    if resp is None:
                        return self.err(503, "node timeout")
                    break
                t = ev.get("type")
                if t == "token":
                    tok, tc = ev.get("token") or "", ev.get("tool_calls") or []
                    text.append(tok)
                    calls.extend(tc)
                    if stream and (tok or tc):
                        if resp is None:
                            resp = web.StreamResponse(headers={"Content-Type": "application/x-ndjson"})
                            await resp.prepare(request)
                        await resp.write(json.dumps(chunk(tok, tc)).encode() + b"\n")
                elif t == "completed":
                    done_ok = True
                    stats = {"prompt_eval_count": prompt_tokens, "eval_count": int(ev.get("tokens") or 0), "done_reason": "stop"}
                    if stream:
                        if resp is None:
                            resp = web.StreamResponse(headers={"Content-Type": "application/x-ndjson"})
                            await resp.prepare(request)
                        await resp.write(json.dumps(chunk("", None, True, stats)).encode() + b"\n")
                        await resp.write_eof()
                        return resp
                    return web.json_response(chunk("".join(text), calls, True, stats))
                elif t == "error":
                    if resp is None:
                        return self.err(503, "node error: " + str((ev.get("error") or {}).get("code", "error")))
                    await resp.write(json.dumps({"error": "node error"}).encode() + b"\n")
                    break
            return resp if resp is not None else self.err(503, "node failure")
        finally:
            if not done_ok:
                p.queue.append(self.sign({"command_id": secrets.token_hex(8), "type": "cancel_job", "cancel_job": {"job_id": job_id}}))
