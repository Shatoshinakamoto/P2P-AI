"""Model catalog, completions, embeddings, show, ps and pull routes (parity with the Go gateway's api_*.go).

Purpose: stock OpenAI and Ollama clients (agents, RAG pipelines, the Ollama CLI) need more than chat. This module adds
    GET  /v1/models, GET /v1/models/{id}, GET /api/tags, GET /api/ps   live catalog filtered by the key's allow-list
    POST /api/show                                                    model metadata
    POST /v1/completions                                              legacy OpenAI text completion
    POST /v1/embeddings, POST /api/embed, POST /api/embeddings        embeddings via signed /api/embed node calls
    POST /api/pull (admin)                                            pull into the gateway's own Ollama, digest checked
Behaviour and wire formats are those of the Go gateway (docs/features/gateway-api-routes.md). This gateway has no
attached NODE-SPEC nodes, so /api/pull targets only the local Ollama ("peer_ids" answers 404).

Inputs / trust boundaries: client bodies (untrusted, capped by GATEWAY_MAX_BODY_BYTES, validated here); node answers
(untrusted contributor data, read through a size limit and validated); the local Ollama (operator trusted, bounded).

Security controls:
  - OWASP API5 / CWE-639: one entitlement check (core.may_use) for listing and use; a refused model answers 404 like
    an unknown one, so allow-lists cannot be probed (CWE-204).
  - OWASP API4 / CWE-770 / NIST SC-5: rate limit, quota and concurrency limits as for chat; <=256 embedding inputs.
  - CWE-400 / CWE-20: bounded reads of node and Ollama answers; vectors checked (count, equal length, finite).
  - CWE-345 / CWE-522: node calls HMAC-signed; client credentials never forwarded.
  - CWE-200: /api/show never returns modelfile or license (paths on the gateway host); no endpoints or node ids.
  - CWE-494 / NIST SI-7: a pulled model whose digest does not match, or cannot be read back ("digest_unverified"),
    is kept out of routing and deleted again; when the delete fails the result says "digest_mismatch_not_removed"
    and the model stays out of routing (fail closed). aiohttp does not cancel a handler when its client
    disconnects (handler_cancellation is off), so the check also runs when the admin goes away.
  - NIST AC-6, AU-2: /api/pull is admin only, one at a time, and logged with the admin key id (never the key).
  - CWE-494 / CWE-345: under GATEWAY_MODEL_CATALOG_FILE (model_catalog.py) the lists show a model only where routing
    would use it (listed, and the node proves the pinned digest); embeddings refuse unlisted models; /api/pull pulls
    only catalog models and always checks the pinned digest (a different "digest" is 400).

Dependencies: aiohttp (already the gateway's HTTP stack); standard library otherwise.
"""
from __future__ import annotations

import asyncio
import base64
import hashlib
import json
import logging
import math
import re
import struct
from typing import Any, Dict, List, Optional, Tuple

import aiohttp
from aiohttp import web

from .options import check_options
from .core import (MODEL_NAME_RE, estimate_tokens, gzip_body, may_use, meets_trust, model_base, model_vram_gb, sign_request,
                   validate_messages)

log = logging.getLogger("p2p-gateway")

MAX_EMBED_INPUTS = 256
MAX_EMBED_DIMS = 65536
MAX_EMBED_REPLY = 64 << 20
MAX_SHOW_BYTES = 4 << 20
SHOW_TIMEOUT_S = 10
PULL_TIMEOUT_S = 30 * 60
DIGEST_RE = re.compile(r"^(sha256:)?[0-9a-f]{64}$")
ANY_DIGEST = "*"  # stored for a local model name whose pull could not be checked: every digest of it is rejected
# Fields /api/show passes through from the local Ollama; "modelfile" and "license" are left out (CWE-200).
SHOW_FIELDS = ("parameters", "template", "details", "model_info", "capabilities", "modified_at")


def _api_error():
    from .server import ApiError  # late import: server imports this module
    return ApiError


def model_not_found():
    """One answer for unknown, unserved and not-allowed models (CWE-204)."""
    return _api_error()(404, "model not found", "model_not_found")


def _is_int(v: Any) -> bool:
    return isinstance(v, int) and not isinstance(v, bool)


def _is_num(v: Any) -> bool:
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v)


async def read_limited(resp: aiohttp.ClientResponse, limit: int) -> bytes:
    """Read a response body, failing when it exceeds limit bytes (CWE-400)."""
    buf = bytearray()
    async for chunk in resp.content.iter_chunked(65536):
        buf.extend(chunk)
        if len(buf) > limit:
            raise ValueError("response too large")
    return bytes(buf)


def parse_completion(body: Dict[str, Any]):
    """Validate a /v1/completions body and return the canonical request (server.Canon, api "completions").

    Accepted: model, prompt (string or list of one string), max_tokens (default 16, as in the OpenAI API; lowered to
    GATEWAY_MAX_OUTPUT_TOKENS), temperature, top_p and seed (ranges as in options.check_options), stop (string or <=4
    strings), stream, stream_options.include_usage, user (ignored).
    Refused with 400: suffix, echo, logprobs, n/best_of other than 1, several prompts, token-id prompts (CWE-20).
    """
    from .server import Canon
    ApiError = _api_error()

    def bad(msg):
        return ApiError(400, msg, "invalid_request")

    model = body.get("model")
    if not isinstance(model, str) or not model or len(model) > 200:
        raise bad("model is required")
    prompt = body.get("prompt")
    if isinstance(prompt, list):
        if len(prompt) != 1 or not isinstance(prompt[0], str):
            raise bad("prompt must be a string or a list of one string")
        prompt = prompt[0]
    if not isinstance(prompt, str):
        raise bad("prompt is required")
    if body.get("suffix"):
        raise bad("suffix is not supported")
    if body.get("echo") is True:
        raise bad("echo is not supported")
    if body.get("logprobs") is not None:
        raise bad("logprobs is not supported")
    for f in ("n", "best_of"):
        if body.get(f) is not None and body.get(f) != 1:
            raise bad(f + " must be 1")
    msgs = [{"role": "user", "content": prompt}]
    err = validate_messages(msgs)
    if err:
        raise bad(err)
    opts: Dict[str, Any] = {"num_predict": 16}
    mt = body.get("max_tokens")
    if mt is not None:
        if not _is_int(mt) or not 1 <= mt <= 1_000_000:
            raise bad("max_tokens must be a positive integer")
        opts["num_predict"] = mt
    for f in ("temperature", "top_p", "seed"):
        if body.get(f) is not None:
            opts[f] = body[f]  # checked by check_options below
    stop = body.get("stop")
    if isinstance(stop, str):
        if len(stop) > 200:
            raise bad("invalid stop")
        opts["stop"] = [stop]
    elif isinstance(stop, list):
        if len(stop) > 4 or not all(isinstance(x, str) and len(x) <= 200 for x in stop):
            raise bad("invalid stop")
        opts["stop"] = stop
    elif stop is not None:
        raise bad("invalid stop")
    err = check_options(opts)  # SECURITY: the same type and range checks as every inference API (CWE-20)
    if err:
        raise bad(err)
    so = body.get("stream_options") if isinstance(body.get("stream_options"), dict) else {}
    return Canon(model, msgs, None, body.get("stream") is True, opts, "completions", bool(so.get("include_usage")))


def finish_reason(r: Dict[str, Any]) -> str:
    return "length" if r.get("done_reason") == "length" else "stop"


def completion_body(model: str, cid: str, created: int, text: str, fr: Optional[str], usage: Optional[dict]) -> Dict[str, Any]:
    d: Dict[str, Any] = {"id": cid, "object": "text_completion", "created": created, "model": model,
                         "choices": [{"text": text, "index": 0, "logprobs": None, "finish_reason": fr}]}
    if usage is not None:
        d["usage"] = usage
    return d


def parse_embed(body: Dict[str, Any], path: str) -> Dict[str, Any]:
    """Validate an embeddings body for /v1/embeddings, /api/embed or /api/embeddings (CWE-20)."""
    ApiError = _api_error()

    def bad(msg):
        return ApiError(400, msg, "invalid_request")

    model = body.get("model")
    if not isinstance(model, str) or not MODEL_NAME_RE.match(model):
        raise bad("model is required")
    api = {"/v1/embeddings": "openai", "/api/embed": "ollama", "/api/embeddings": "legacy"}[path]
    field = "prompt" if api == "legacy" else "input"
    v = body.get(field)
    if isinstance(v, str):
        inputs = [v]
    elif isinstance(v, list) and api != "legacy":
        if not 1 <= len(v) <= MAX_EMBED_INPUTS:
            raise bad(f"input must hold 1 to {MAX_EMBED_INPUTS} strings")
        if not all(isinstance(x, str) for x in v):
            raise bad("input must be a string or a list of strings")
        inputs = list(v)
    else:
        raise bad(field + " is required" if v is None else field + " must be a string" + ("" if api == "legacy" else " or a list of strings"))
    if any(x == "" for x in inputs):
        raise bad(field + " must not be empty")
    fmt = body.get("encoding_format") or "float"
    if api == "openai" and fmt not in ("float", "base64"):
        raise bad("encoding_format must be float or base64")
    node: Dict[str, Any] = {}
    dims = body.get("dimensions")
    if dims is not None:
        if not _is_int(dims) or not 1 <= dims <= MAX_EMBED_DIMS:
            raise bad("dimensions out of range")
        node["dimensions"] = dims
    if api != "openai":
        if body.get("truncate") is not None:
            if not isinstance(body["truncate"], bool):
                raise bad("truncate must be a boolean")
            node["truncate"] = body["truncate"]
        o = body.get("options")
        if isinstance(o, dict) and _is_int(o.get("num_ctx")) and 1 <= o["num_ctx"] <= 1 << 20:
            node["options"] = {"num_ctx": o["num_ctx"]}  # SECURITY: allow-listed option only
    return {"model": model, "inputs": inputs, "api": api, "base64": api == "openai" and fmt == "base64", "node": node}


def valid_vectors(v: Any, want: int) -> bool:
    if not isinstance(v, list) or len(v) != want or want == 0 or not isinstance(v[0], list):
        return False
    dims = len(v[0])
    if not 0 < dims <= MAX_EMBED_DIMS:
        return False
    return all(isinstance(x, list) and len(x) == dims and all(_is_num(f) for f in x) for x in v)


def float32_b64(vec: List[float]) -> str:
    return base64.b64encode(struct.pack("<%df" % len(vec), *vec)).decode()


class ApiRoutesMixin:
    """Routes added to server.Gateway. Uses its auth, enforce, json_body, registry, keys, session and config."""

    _pulling = False

    def add_api_routes(self, r: web.UrlDispatcher) -> None:
        r.add_get("/v1/models", self.models_openai)
        r.add_get("/v1/models/{id:.+}", self.model_get)
        r.add_get("/api/tags", self.models_ollama)
        r.add_get("/api/ps", self.models_ps)
        r.add_post("/api/show", self.show)
        r.add_post("/v1/completions", self.completions)
        r.add_post("/v1/embeddings", self.embeddings)
        r.add_post("/api/embed", self.embeddings)
        r.add_post("/api/embeddings", self.embeddings)
        r.add_post("/api/pull", self.pull)

    # ------------------------------------------------------------ catalog
    def catalog(self, key) -> List[Dict[str, Any]]:
        """Models that an online node with fewer than 3 failures and enough memory serves now, filtered by key.

        A node past its heartbeat timeout drops out at once (stale-node expiry), as routing stops using it.
        Security: only nodes at or above the key's min_trust count, so a key never sees a model that only lower-trust
        nodes serve (gateway-trust-levels.md, NIST AC-4); then the key's model allow-list (may_use, OWASP API5).
        """
        agg: Dict[str, Dict[str, Any]] = {}
        for n in list(self.registry.nodes.values()):
            if not self.registry.online(n) or n.failures >= 3:
                continue
            if key is not None and not meets_trust(n.trust, key.min_trust):
                continue  # SECURITY: trust filter, the same rule as routing
            for m in n.models:
                if n.cluster != "distributed" and not n.can_serve(m, model_vram_gb(m, self.cfg.model_vram_gb)):
                    continue
                if self.registry.catalog_reason(n, m):
                    continue  # SECURITY: under the model catalog, the same digest rule as routing (CWE-494)
                a = agg.setdefault(m, {"providers": 0, "clusters": set(), "http": 0})
                a["providers"] += 1
                a["clusters"].add(n.cluster)
                if n.cluster != "distributed":
                    a["http"] += 1
        return [{"id": m, "providers": a["providers"], "clusters": sorted(a["clusters"]), "digests": [], "http": a["http"]}
                for m, a in sorted(agg.items()) if key is None or may_use(key, m)]

    def catalog_entry(self, key, model: str) -> Optional[Dict[str, Any]]:
        for c in self.catalog(key):
            if c["id"] == model or model_base(c["id"]) == model_base(model):
                return c
        return None

    def openai_model(self, c: Dict[str, Any]) -> Dict[str, Any]:
        return {"id": c["id"], "object": "model", "created": int(self.started), "owned_by": "p2p-network",
                "p2p": {"providers": c["providers"], "clusters": c["clusters"], "digests": c["digests"], "embeddings": c["http"] > 0}}

    @staticmethod
    def ollama_model(c: Dict[str, Any]) -> Dict[str, Any]:
        return {"name": c["id"], "model": c["id"], "size": 0, "details": {}, "p2p": {"providers": c["providers"], "digests": c["digests"]}}

    @staticmethod
    def cacheable(request: web.Request, body: Any) -> web.Response:
        """JSON with an ETag; 304 when If-None-Match matches. Per-key content: private, revalidate."""
        data = json.dumps(body, separators=(",", ":")).encode()
        tag = '"' + hashlib.sha256(data).hexdigest()[:24] + '"'
        h = {"ETag": tag, "Cache-Control": "private, no-cache", "Vary": "Authorization, x-api-key"}
        for t in request.headers.get("If-None-Match", "").split(","):
            t = t.strip()
            if t.startswith("W/"):
                t = t[2:]
            if t in (tag, "*"):
                return web.Response(status=304, headers=h)
        return web.Response(body=data, content_type="application/json", headers=h)

    async def models_openai(self, request):
        key = self.auth(request)
        # SECURITY: deny by default (NIST AC-3): this gateway keeps no peer capability records, so for a requirements
        # filter (GET /v1/models?requirements=..., Go gateway) no peer qualifies and the list is empty, never unfiltered.
        if "requirements" in request.query:
            return self.cacheable(request, {"object": "list", "data": []})
        return self.cacheable(request, {"object": "list", "data": [self.openai_model(c) for c in self.catalog(key)]})

    async def model_get(self, request):
        key = self.auth(request)
        mid = request.match_info["id"]
        c = self.catalog_entry(key, mid) if MODEL_NAME_RE.match(mid) else None
        if c is None:
            raise model_not_found()
        return self.cacheable(request, self.openai_model(c))

    async def models_ollama(self, request):
        key = self.auth(request)
        return self.cacheable(request, {"models": [self.ollama_model(c) for c in self.catalog(key)]})

    async def models_ps(self, request):
        key = self.auth(request)
        return web.json_response({"models": [{**self.ollama_model(c), "size_vram": 0} for c in self.catalog(key)]})

    def _static_endpoint(self, model: Optional[str] = None) -> str:
        for n in self.registry.nodes.values():
            if n.static and (model is None or model in n.models):
                return n.endpoint
        return ""

    async def show(self, request):
        key = self.auth(request)
        b = await self.json_body(request)
        model = b.get("model") or b.get("name")
        if not isinstance(model, str) or not MODEL_NAME_RE.match(model):
            raise _api_error()(400, "model is required", "invalid_request")
        c = self.catalog_entry(key, model)
        if c is None:
            raise model_not_found()
        out: Dict[str, Any] = {"details": {}, "model_info": {}, "capabilities": ["completion"]}
        ep = self._static_endpoint(c["id"])
        if ep and self.session:
            try:
                async with self.session.post(ep + "/api/show", json={"model": c["id"]},
                                             timeout=aiohttp.ClientTimeout(total=SHOW_TIMEOUT_S)) as r:
                    if r.status == 200:
                        meta = json.loads(await read_limited(r, MAX_SHOW_BYTES))
                        if isinstance(meta, dict):
                            out.update({f: meta[f] for f in SHOW_FIELDS if f in meta})
            except (aiohttp.ClientError, ValueError, asyncio.TimeoutError):
                pass  # best effort: fall back to the catalog answer
        out["p2p"] = {"providers": c["providers"], "clusters": c["clusters"], "digests": c["digests"]}
        return web.json_response(out)

    # ------------------------------------------------------------ completions
    async def completions(self, request):
        key, b = await self._auth_body(request)
        return await self.infer(request, key, parse_completion(b))

    # ------------------------------------------------------------ embeddings
    async def embeddings(self, request):
        ApiError = _api_error()
        key, b = await self._auth_body(request)
        q = parse_embed(b, request.path)
        if not may_use(key, q["model"]):
            raise model_not_found()
        # SECURITY: an unlisted model is not served under the model catalog (CWE-494); candidates() below also keeps
        # only nodes that prove the pinned digest.
        if self.registry.model_catalog is not None and self.registry.model_catalog.lookup(q["model"]) is None:
            raise model_not_found()
        if self.global_inflight >= self.cfg.max_concurrent_global:
            raise ApiError(503, "gateway busy", "overloaded", 1)
        if key.role != "admin" and self.key_inflight.get(key.id, 0) >= self.cfg.max_concurrent_per_key:
            raise ApiError(429, "too many concurrent requests", "concurrency_limit", 1)
        # SECURITY: embeddings carry the client's text too, so they follow the chat trust rule: nodes at or above the
        # required level only, no fallback to a lower level (NIST AC-4, SC-24).
        trust = self.required_trust(request, key)
        need = model_vram_gb(q["model"], self.cfg.model_vram_gb)
        cands = self.registry.candidates(q["model"], need, trust)
        if not cands:
            if trust != "public" and self.registry.candidates(q["model"], need, "public"):
                raise ApiError(503, "no node at the required trust level is available", "no_eligible_node", 2)
            raise ApiError(503, "no capacity for this model", "no_capacity", 2)
        self.global_inflight += 1
        self.key_inflight[key.id] = self.key_inflight.get(key.id, 0) + 1
        pt = 0
        try:
            body = {"model": q["model"], "input": q["inputs"], **q["node"]}
            vecs, pt = await self.call_embed(cands, body, len(q["inputs"]))
            if pt <= 0:
                pt = sum(estimate_tokens(s) for s in q["inputs"])
        finally:
            self.global_inflight -= 1
            self.key_inflight[key.id] -= 1
            self.keys.record(key.id, pt, 0)
        if q["api"] == "legacy":
            return web.json_response({"embedding": vecs[0]})
        if q["api"] == "ollama":
            return web.json_response({"model": q["model"], "embeddings": vecs, "prompt_eval_count": pt})
        data = [{"object": "embedding", "index": i, "embedding": float32_b64(v) if q["base64"] else v} for i, v in enumerate(vecs)]
        return web.json_response({"object": "list", "data": data, "model": q["model"],
                                  "usage": {"prompt_tokens": pt, "total_tokens": pt}})

    async def call_embed(self, nodes: List, body: Dict[str, Any], want: int) -> Tuple[List[List[float]], int]:
        """Signed /api/embed on each node in turn; 404/405/501 = no embeddings there (skipped, not a failure)."""
        ApiError = _api_error()
        assert self.session
        raw = json.dumps(body).encode()
        last = "no capacity"
        for n in nodes:
            data, gz = gzip_body(raw, self.cfg.compress_min_bytes) if n.accepts_gzip else (raw, False)
            # SECURITY: signed like chat calls; the client's Authorization is never forwarded (CWE-345, CWE-522)
            h = {"Content-Type": "application/json", **sign_request(self.signing_key, raw)}
            if gz:
                h["Content-Encoding"] = "gzip"
            n.inflight += 1
            try:
                async with self.session.post(n.endpoint + "/api/embed", data=data, headers=h) as r:
                    if r.status in (404, 405, 501):
                        last = "node does not offer embeddings"
                        continue
                    if r.status >= 500:
                        n.failures += 1
                        last = f"node error {r.status}"
                        continue
                    if r.status != 200:
                        raise ApiError(502, f"upstream rejected request ({r.status})", "upstream_error")
                    out = json.loads(await read_limited(r, MAX_EMBED_REPLY))
                    vecs = out.get("embeddings") if isinstance(out, dict) else None
                    if not valid_vectors(vecs, want):  # SECURITY: untrusted node output validated (CWE-20)
                        n.failures += 1
                        last = "node returned invalid response"
                        continue
                    pec = out.get("prompt_eval_count")
                    return vecs, int(pec) if _is_num(pec) and 0 < pec < 1e9 else 0
            except (aiohttp.ClientError, asyncio.TimeoutError, ValueError):
                n.failures += 1
                last = "node unreachable"
            finally:
                n.inflight -= 1
        raise ApiError(502, last, "upstream_error")

    # ------------------------------------------------------------ pull
    async def pull(self, request):
        ApiError = _api_error()
        key = self.auth(request, admin=True)
        b = await self.json_body(request)
        model = b.get("model") or b.get("name")
        if not isinstance(model, str) or not MODEL_NAME_RE.match(model):
            raise ApiError(400, "model is required", "invalid_request")
        digest = b.get("digest") or ""
        if digest and (not isinstance(digest, str) or not DIGEST_RE.match(digest)):
            raise ApiError(400, "digest must be sha256 hex", "invalid_request")
        digest = digest[7:] if digest.startswith("sha256:") else digest
        # SECURITY: under the model catalog only allow-listed models can be pulled, and always with the pinned digest,
        # which is then checked after the pull (CWE-494, CWE-345). A listed name also has an allow-listed registry host
        # (CWE-829), checked when the catalog was loaded.
        cat = self.registry.model_catalog
        if cat is not None:
            entry = cat.lookup(model)
            if entry is None:
                raise ApiError(404, "model is not in the gateway catalog", "model_not_found")
            if digest and digest != entry.digest:
                raise ApiError(400, "digest differs from the gateway catalog", "invalid_request")
            digest = entry.digest
        peers = b.get("peer_ids")
        if peers:
            raise ApiError(404, "node attachment is off", "not_found")  # no attached nodes in this gateway
        if b.get("local") is not True:
            raise ApiError(400, "no target: give local=true", "invalid_request")
        if self._pulling:  # SECURITY: one pull at a time (CWE-770)
            raise ApiError(409, "a pull is already running", "conflict", 30)
        self._pulling = True
        try:
            log.info("pull: admin key %s requested model %s, local=true", key.id, model)
            ok, code = await self.pull_local(model, digest)
            log.info("pull: model %s on local ok=%s error=%s", model, ok, code)
        finally:
            self._pulling = False
        res = {"target": "local", "ok": ok}
        if code:
            res["error"] = code
        return web.json_response({"status": "success" if ok else "failed", "model": model, "digest": digest or None,
                                  "results": [res]}, status=200 if ok else 502)

    async def pull_local(self, model: str, digest: str) -> Tuple[bool, str]:
        ep = self._static_endpoint()
        if not ep or not self.session:
            return False, "no_local_ollama"
        t = aiohttp.ClientTimeout(total=PULL_TIMEOUT_S)
        try:
            async with self.session.post(ep + "/api/pull", json={"model": model, "stream": False}, timeout=t,
                                         allow_redirects=False) as r:
                st = json.loads(await read_limited(r, 1 << 20)) if r.status == 200 else {}
            if not isinstance(st, dict) or st.get("status") != "success":
                return False, "pull_failed"
            if digest:
                # The local Ollama's tags; None when they cannot be read (an error, an oversized or malformed answer).
                listed: Optional[list] = None
                try:
                    async with self.session.get(ep + "/api/tags", timeout=t, allow_redirects=False) as r:
                        if r.status == 200:
                            tags = json.loads(await read_limited(r, 4 << 20))
                            if isinstance(tags, dict) and isinstance(tags.get("models"), list):
                                listed = [m for m in tags["models"] if isinstance(m, dict)]
                except (aiohttp.ClientError, asyncio.TimeoutError, ValueError):
                    listed = None

                def same(m: dict) -> bool:
                    return model_base(str(m.get("name", ""))) == model_base(model)

                match = listed is not None and any(
                    same(m) and str(m.get("digest", "")).removeprefix("sha256:") == digest for m in listed)
                if not match:
                    # SECURITY: content that does not match the requested digest, or whose digest cannot be read
                    # back, is kept out of routing and removed again (CWE-494, fail closed). The rejection is recorded
                    # first, so it stays out of service if the delete fails.
                    if listed is None:
                        self.rejected_local[model_base(model)] = ANY_DIGEST
                    for m in listed or []:
                        if same(m):
                            self.rejected_local[str(m.get("name", ""))] = str(m.get("digest", "")).removeprefix("sha256:")
                    removed = False
                    try:
                        async with self.session.delete(ep + "/api/delete", json={"model": model}, timeout=t,
                                                       allow_redirects=False) as d:
                            removed = d.status == 200
                    except (aiohttp.ClientError, asyncio.TimeoutError):
                        pass
                    await self.refresh_local()  # routing drops the rejected model at once
                    code = ("digest_unverified" if listed is None else
                            "digest_mismatch" if removed else "digest_mismatch_not_removed")
                    if listed is None or not removed:
                        log.warning("pull: SECURITY: model %s could not be verified or deleted from the local Ollama (%s); "
                                    "it is not routed, check and remove it by hand", model, code)
                    return False, code
        except (aiohttp.ClientError, asyncio.TimeoutError, ValueError, AttributeError):
            return False, "unreachable"
        # the admin pulled this name again and it passed (or no digest was asked): route it again
        for name in [n for n in self.rejected_local if model_base(n) == model_base(model)]:
            del self.rejected_local[name]
        await self.refresh_local()  # the catalog shows the new model at once
        return True, ""

    def is_rejected_local(self, name: str, digest: str) -> bool:
        """Whether the local Ollama's model name currently has a digest rejected by a pull (a new digest is routed).

        A name whose pull could not be checked (ANY_DIGEST) is rejected with every digest until a later pull of it
        passes; the lookup also tries the name without ":latest".
        """
        d = self.rejected_local.get(name)
        if d is not None and (d == ANY_DIGEST or d == digest.removeprefix("sha256:")):
            return True
        return self.rejected_local.get(model_base(name)) == ANY_DIGEST


__all__ = ["ApiRoutesMixin", "parse_completion", "completion_body", "finish_reason", "model_not_found"]
