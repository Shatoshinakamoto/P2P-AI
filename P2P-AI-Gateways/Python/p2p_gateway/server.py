"""HTTP server: OpenAI + Ollama compatible agentic API, node enrollment, tiered routing, admin.

Trust boundaries: clients (untrusted, API key), nodes (untrusted contributors, enrolled), operator (admin key).
Controls: per-IP/per-key rate limits, quotas, body caps, SSRF checks, signed node requests, tool-call filtering,
no tool execution anywhere (CWE-78/94), trust-level routing (docs/features/gateway-trust-levels.md), and the optional
model catalog (model_catalog.py: unlisted models 404, catalog models only from nodes proving the pinned digest,
CWE-494/CWE-345). See ../../SPEC.md.
"""
from __future__ import annotations

import asyncio
import dataclasses
import hmac
import json
import logging
import os
import re
import secrets
import ssl
import time
from collections import OrderedDict
from pathlib import Path
from typing import Any, AsyncIterator, Dict, List, Optional, Tuple

import aiohttp
from aiohttp import web

from .admin_observe import (AuditLog, UsageHistory, admin_source_allowed, is_admin_path, load_history, parse_admin_allow,
                            save_history)
from .api_routes import ApiRoutesMixin, completion_body, finish_reason, model_not_found
from .config import Config
from .logsetup import ID_RE, new_request_id
from .metrics import (LAT_DISPATCH, LAT_FIRST_TOKEN, LAT_NODE_FIRST_CHUNK, LAT_NODE_LOAD, LAT_NODE_PROMPT_EVAL,
                      LAT_TOKEN_RATE, Metrics, classify_route)
from .options import OPTION_KEYS, cap_output, check_options
from .core import (AuthFailTracker, KeyStore, RateLimiter, Registry, check_endpoint, compress_messages, estimate_tokens,
                   filter_tool_calls, gzip_body, may_use, model_vram_gb, parse_trust, sign_request, stricter_trust,
                   validate_messages, validate_tools)
from .model_catalog import load_model_catalog, model_key, norm_digest

VERSION = "1.0.0"
#: Highest generation speed recorded in the latency metrics (tokens/s); a node reporting more is ignored (CWE-20).
MAX_TOKEN_RATE = 100000
log = logging.getLogger("p2p-gateway")
ASSETS = Path(__file__).resolve().parent.parent / "assets"
NAME_RE = re.compile(r"^[\w .@-]{1,64}$")


class ApiError(Exception):
    def __init__(self, status: int, message: str, code: str = "error", retry_after: float = 0):
        self.status, self.message, self.code, self.retry_after = status, message, code, retry_after


def refuse_requirements(b: dict) -> None:
    """Refuse a chat request that asks for peer capabilities ("requirements") with 503 no_capacity.

    This gateway keeps no peer capability records (only the Go gateway does, for nodes on its attachment port), so no
    peer can be shown to meet any requirements. The Go gateway answers the same 503 when no peer meets them
    (docs/features/peer-capabilities.md). A missing or null "requirements" is a plain request.

    Security: deny by default (NIST AC-3, CWE-636). The request used to be routed to any peer, so a client that asked
    for a toolchain or OS could be answered by a peer without it and not know it.
    """
    if b.get("requirements") is not None:
        raise ApiError(503, "no peer meets the requirements: this gateway keeps no peer capability records "
                       "(the Go gateway does)", "no_capacity")


class Job:
    """trust: the level the request required. The job record never names the nodes that served it."""

    def __init__(self, owner: str, model: str, trust: str = "private"):
        self.id = "job-" + secrets.token_hex(8)
        self.owner, self.model, self.trust = owner, model, trust
        self.state, self.stage, self.progress, self.eta_s, self.tier = "queued", "queued", 0.0, 0.0, ""
        self.bytes_raw = self.bytes_sent = 0
        self.started = time.monotonic()

    def public(self) -> Dict[str, Any]:
        return {"id": self.id, "state": self.state, "stage": self.stage, "progress": round(self.progress, 3),
                "eta_s": round(self.eta_s, 2), "tier": self.tier, "model": self.model, "trust": self.trust,
                "bytes_raw": self.bytes_raw, "bytes_sent": self.bytes_sent}


class Canon:
    """Canonical (Ollama-style) request regardless of the client API."""

    def __init__(self, model, messages, tools, stream, options, api, include_usage=False):
        self.model, self.messages, self.tools, self.stream = model, messages, tools, stream
        self.options, self.api, self.include_usage = options, api, include_usage

    @property
    def sse(self) -> bool:
        """Whether a stream is OpenAI server-sent events (chat or legacy completions) rather than Ollama NDJSON."""
        return self.api in ("openai", "completions")

    def node_body(self, messages=None, stream=None, tools="keep", options=None) -> Dict[str, Any]:
        b: Dict[str, Any] = {"model": self.model, "messages": messages if messages is not None else self.messages,
                             "stream": self.stream if stream is None else stream, "options": options or self.options}
        t = self.tools if tools == "keep" else tools
        if t:
            b["tools"] = t
        return b


def _text_of(content: Any) -> str:
    if isinstance(content, list):
        return "".join(p.get("text", "") for p in content if isinstance(p, dict) and p.get("type") == "text")
    if content is None:
        return ""
    if not isinstance(content, str):
        raise ApiError(400, "message content must be a string", "invalid_request")
    return content


def parse_openai(body: Dict[str, Any]) -> Canon:
    model = body.get("model")
    if not isinstance(model, str) or not model or len(model) > 200:
        raise ApiError(400, "model is required", "invalid_request")
    raw = body.get("messages")
    if not isinstance(raw, list):
        raise ApiError(400, "messages must be a list", "invalid_request")
    msgs, id_to_name = [], {}
    for m in raw:
        if not isinstance(m, dict):
            raise ApiError(400, "invalid message", "invalid_request")
        out: Dict[str, Any] = {"role": m.get("role"), "content": _text_of(m.get("content"))}
        calls = []
        for c in m.get("tool_calls") or []:
            fn = (c or {}).get("function") or {}
            args = fn.get("arguments", {})
            if isinstance(args, str):
                try:
                    args = json.loads(args or "{}")
                except json.JSONDecodeError:
                    raise ApiError(400, "tool call arguments must be JSON", "invalid_request")
            if c.get("id"):
                id_to_name[c["id"]] = fn.get("name")
            calls.append({"function": {"name": fn.get("name"), "arguments": args}})
        if calls:
            out["tool_calls"] = calls
        if m.get("role") == "tool":
            out["tool_name"] = m.get("name") or id_to_name.get(m.get("tool_call_id"), "")
        msgs.append(out)
    err = validate_messages(msgs) or validate_tools(body.get("tools"))
    if err:
        raise ApiError(400, err, "invalid_request")
    # SECURITY: generation options are type- and range-checked (options.check_options) and the output length is capped
    # in infer (cap_output); invalid values get 400 (CWE-20, CWE-770)
    opts: Dict[str, Any] = {f: body[f] for f in ("temperature", "top_p", "seed") if body.get(f) is not None}
    mt = body.get("max_tokens")
    if mt is None:
        mt = body.get("max_completion_tokens")
    if mt is not None:
        if isinstance(mt, bool) or not isinstance(mt, (int, float)) or mt != int(mt) or mt < 1:
            raise ApiError(400, "max_tokens must be a positive integer", "invalid_request")
        opts["num_predict"] = int(mt)
    if body.get("stop") is not None:
        if isinstance(body["stop"], list) and len(body["stop"]) > 4:  # OpenAI's own limit
            raise ApiError(400, "invalid stop", "invalid_request")
        opts["stop"] = body["stop"]
    err = check_options(opts)
    if err:
        raise ApiError(400, err, "invalid_request")
    so = body.get("stream_options") if isinstance(body.get("stream_options"), dict) else {}
    return Canon(model, msgs, body.get("tools"), bool(body.get("stream")), opts, "openai", bool(so.get("include_usage")))


def parse_ollama(body: Dict[str, Any], generate: bool) -> Canon:
    model = body.get("model")
    if not isinstance(model, str) or not model or len(model) > 200:
        raise ApiError(400, "model is required")
    if generate:
        prompt = body.get("prompt")
        if not isinstance(prompt, str):
            raise ApiError(400, "prompt is required")
        msgs = ([{"role": "system", "content": body["system"]}] if isinstance(body.get("system"), str) else []) + \
               [{"role": "user", "content": prompt}]
    else:
        msgs = body.get("messages")
        err = validate_messages(msgs)
        if err:
            raise ApiError(400, err)
        for m in msgs:
            for c in m.get("tool_calls") or []:
                a = c.get("function", {}).get("arguments")
                if isinstance(a, str):
                    try:
                        c["function"]["arguments"] = json.loads(a or "{}")
                    except json.JSONDecodeError:
                        raise ApiError(400, "tool call arguments must be JSON")
    err = validate_tools(body.get("tools"))
    if err:
        raise ApiError(400, err)
    o = body.get("options") if isinstance(body.get("options"), dict) else {}
    # SECURITY: only allow-listed keys are copied, then type- and range-checked; output capped in infer (CWE-20, CWE-770)
    opts = {k: o[k] for k in OPTION_KEYS if k in o}
    err = check_options(opts)
    if err:
        raise ApiError(400, err, "invalid_request")
    return Canon(model, msgs, body.get("tools"), body.get("stream", True) is not False, opts,
                 "generate" if generate else "ollama")


def to_openai_calls(calls: List[dict]) -> List[dict]:
    return [{"index": i, "id": "call_" + secrets.token_hex(6), "type": "function",
             "function": {"name": c["function"]["name"], "arguments": json.dumps(c["function"].get("arguments") or {})}}
            for i, c in enumerate(calls)]


def now_iso() -> str:
    return time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime())


class Gateway(ApiRoutesMixin):
    """The gateway. Model catalog, completions, embeddings, show and pull routes come from ApiRoutesMixin."""

    def __init__(self, cfg: Config):
        # The operator's model allow-list: loaded by Config.from_env, or here for a Config built in code (tests). A bad
        # file raises CatalogError, so the gateway does not start without it (fail closed, CWE-636).
        catalog = cfg.model_catalog if cfg.model_catalog is not None else load_model_catalog(cfg.model_catalog_file)
        if catalog is not None:
            # A catalog entry's vram_gb sizes the model unless GATEWAY_MODEL_VRAM_GB already does (as in Go).
            cfg = dataclasses.replace(cfg, model_catalog=catalog, model_vram_gb={**catalog.sizes(), **cfg.model_vram_gb})
        self.cfg = cfg
        self.keys = KeyStore(cfg.admin_key, cfg.default_monthly_tokens, cfg.state_file, cfg.default_min_trust)
        self.audit = AuditLog()  # admin changes and refusals (admin_observe.py)
        self.usage_hist = UsageHistory()
        self.keys.hist = self.usage_hist
        self._admin_nets = parse_admin_allow(cfg.admin_allow_cidrs)
        load_history(cfg.admin_history_file, self.audit, self.usage_hist, cfg.admin_history_days)
        self.registry = Registry(cfg.clusters, cfg.heartbeat_timeout_sec)
        self.registry.model_catalog = catalog
        self.ip_limit = RateLimiter(cfg.ip_rate_rps, cfg.ip_rate_burst)
        self.key_limit = RateLimiter(cfg.key_rate_rps, cfg.key_rate_burst)
        self.fails = AuthFailTracker(cfg.auth_fail_limit)
        self.signing_key = (cfg.signing_key or secrets.token_hex(32)).encode()
        self.jobs: "OrderedDict[str, Job]" = OrderedDict()
        self.key_inflight: Dict[str, int] = {}
        self.global_inflight = 0
        self.avg_stage_s = 2.0
        self.started = time.time()
        self.metrics = Metrics()
        self.session: Optional[aiohttp.ClientSession] = None
        # Local Ollama model name -> digest that failed a /api/pull digest check (api_routes.pull_local). refresh_local
        # keeps that name out of routing while Ollama still reports that digest, even if the delete failed (CWE-494).
        self.rejected_local: Dict[str, str] = {}
        if cfg.ollama_url:
            # The operator's own GATEWAY_OLLAMA_URL node is the only node that starts at the private level.
            self.registry.register("local-ollama", "gpu", cfg.local_vram_gb, 0, 0, cfg.ollama_url, [], False, static=True,
                                   trust="private")

    # ------------------------------------------------------------ plumbing
    def app(self) -> web.Application:
        app = web.Application(middlewares=[self.mw], client_max_size=self.cfg.max_body_bytes)
        app.on_response_prepare.append(self._add_request_id)  # also reaches streams, whose headers go out early
        r = app.router
        r.add_get("/health", self.health)
        r.add_get("/metrics", self.serve_metrics)
        r.add_get("/admin", self.admin_page)
        r.add_get("/admin/app.js", self.admin_js)
        r.add_get("/admin/app.css", self.admin_css)
        r.add_post("/v1/nodes/register", self.node_register)
        r.add_post("/v1/nodes/heartbeat", self.node_heartbeat)
        r.add_delete("/v1/nodes/{id}", self.node_delete)
        r.add_get("/v1/status", self.status)
        r.add_post("/v1/admin/rebalance", self.rebalance)
        r.add_post("/v1/admin/keys", self.key_create)
        r.add_get("/v1/admin/keys", self.key_list)
        r.add_delete("/v1/admin/keys/{id}", self.key_delete)
        r.add_get("/v1/admin/usage", self.admin_usage)
        r.add_get("/v1/admin/audit", self.admin_audit)
        r.add_get("/v1/admin/usage/history", self.admin_usage_history)
        r.add_post("/v1/admin/nodes/{id}/trust", self.node_set_trust)
        r.add_get("/v1/admin/models/catalog", self.model_catalog_get)
        r.add_get("/v1/usage", self.usage)
        self.add_api_routes(r)  # /v1/models, /api/tags, /api/ps, /api/show, /v1/completions, embeddings, /api/pull
        r.add_get("/api/version", self.version)
        r.add_get("/v1/jobs/{id}", self.job_get)
        r.add_post("/v1/chat/completions", self.chat_openai)
        r.add_post("/api/chat", self.chat_ollama)
        r.add_post("/api/generate", self.generate_ollama)
        app.on_startup.append(self._startup)
        app.on_cleanup.append(self._cleanup)
        return app

    async def _startup(self, app: web.Application) -> None:
        self.session = aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=self.cfg.node_timeout_sec, connect=10))
        self._task = asyncio.create_task(self._loop())

    async def _cleanup(self, app: web.Application) -> None:
        self._task.cancel()
        self.keys.save()
        self._save_admin_history()
        if self.session:
            await self.session.close()

    def _save_admin_history(self) -> None:
        save_history(self.cfg.admin_history_file, self.audit, self.usage_hist, self.cfg.admin_history_days)

    async def _loop(self) -> None:
        while True:
            try:
                await self.refresh_local()
                self.registry.rebalance()
                self.keys.save()
                self._save_admin_history()
            except asyncio.CancelledError:
                raise
            except Exception:  # noqa: BLE001 - background loop must survive
                log.exception("maintenance loop error")
            await asyncio.sleep(self.cfg.rebalance_interval_sec)

    async def refresh_local(self) -> None:
        # A snapshot: a node may register while this loop waits on the network, which changed the dict mid-iteration
        # (RuntimeError) and skipped the rest of the maintenance pass (rebalance, key save).
        for n in [x for x in self.registry.nodes.values() if x.static]:
            if n.static and self.session:
                try:
                    async with self.session.get(n.endpoint + "/api/tags", timeout=aiohttp.ClientTimeout(total=5)) as r:
                        r.raise_for_status()  # an error answer is not a heartbeat
                        data = await r.json()
                        # SECURITY: content that failed a pull's digest check is never routed (CWE-494)
                        listed = [m for m in data.get("models", []) if isinstance(m, dict) and isinstance(m.get("name"), str)
                                  and not self.is_rejected_local(m["name"], str(m.get("digest", "")))]
                        models = [m["name"] for m in listed]
                        # The digests the model catalog compares with its pins (Registry.catalog_reason). Only values
                        # shaped like a sha256 digest are kept; anything else counts as "no digest" (CWE-20).
                        digests = {}
                        for m in listed:
                            d = norm_digest(str(m.get("digest", "")))
                            if len(d) == 64 and all(ch in "0123456789abcdef" for ch in d):
                                digests[model_key(m["name"])] = d
                        n.digests = digests
                        # A reachable local Ollama counts as a heartbeat, which also clears its failure count, as in the
                        # Go gateway. Without it three transient errors took the local node out of routing for good.
                        self.registry.heartbeat(n, models)
                except Exception:  # noqa: BLE001
                    pass

    @staticmethod
    async def _add_request_id(request: web.Request, resp: web.StreamResponse) -> None:
        resp.headers["X-Request-Id"] = request.get("p2p_rid", "")

    def _access_log(self, request: web.Request, status: int, t0: float) -> None:
        """One line per request (docs/features/gateway-structured-logs.md). Never logs bodies, credentials or
        query strings: the path is request.path (no query), cut to 128 bytes (CWE-532, CWE-117)."""
        route = classify_route(request.path)
        if status < 400 and route in ("health", "metrics"):
            return  # SECURITY: probes would flood the log (CWE-779)
        f = {"request_id": request.get("p2p_rid", ""), "method": request.method, "route": route,
             "path": request.path.encode("utf-8", "replace")[:128].decode("utf-8", "ignore"), "status": status,
             "duration_ms": int((time.monotonic() - t0) * 1000), "client_ip": request.remote or "?"}
        for k, src in (("client_request_id", "p2p_crid"), ("key_id", "p2p_key_id"), ("error_code", "p2p_err")):
            if request.get(src):
                f[k] = request[src]
        level = logging.ERROR if status >= 500 else logging.WARNING if status >= 400 else logging.INFO
        log.log(level, "request " + " ".join(f"{k}={v}" for k, v in f.items()) if self.cfg.log_format == "text"
                else "request", extra={"access": f})

    @web.middleware
    async def mw(self, request: web.Request, handler):
        ip = request.remote or "?"
        t0 = time.monotonic()
        request["p2p_rid"] = new_request_id()  # SECURITY: generated here, never the client's value (CWE-117)
        crid = request.headers.get("X-Request-Id", "")
        if ID_RE.match(crid):
            request["p2p_crid"] = crid
        request["p2p_t0"] = t0  # arrival time, for the latency metrics (time to first token, dispatch wait)
        try:
            lock = self.fails.locked_for(ip)
            if lock > 0:
                raise ApiError(429, "too many failed authentication attempts", "locked_out", lock)
            ok, ra = self.ip_limit.allow(ip)
            if not ok:  # SECURITY: pre-auth flood protection (NIST SC-5, CWE-770)
                raise ApiError(429, "rate limit exceeded", "rate_limit_exceeded", ra)
            # SECURITY: with GATEWAY_ADMIN_ALLOW_CIDRS set, other addresses are refused before the key is checked
            # (NIST AC-3(7), CWE-284); the address is the TCP peer, so a forwarded header cannot fake it.
            if self._admin_nets and is_admin_path(request.path) and not admin_source_allowed(self._admin_nets, ip):
                self.metrics.observe_auth_failure()
                raise ApiError(403, "admin access is not allowed from this address", "forbidden")
            resp = await handler(request)
        except ApiError as e:
            resp = self.error(request, e)
        except web.HTTPRequestEntityTooLarge:
            resp = self.error(request, ApiError(413, "request too large", "too_large"))
        except web.HTTPNotFound:
            # Same answer as the other three gateways for an unknown route (conformance case
            # errors.unknown-v1-route): code not_found, never aiohttp's own wording.
            resp = self.error(request, ApiError(404, "not found", "not_found"))
        except web.HTTPException as e:
            resp = self.error(request, ApiError(e.status, e.reason or "error", "http_error"))
        except Exception:  # noqa: BLE001
            log.exception("unhandled error")  # SECURITY: details logged, never returned (CWE-209)
            resp = self.error(request, ApiError(500, "internal error", "internal"))
        if not resp.prepared:
            self.harden(resp)
        self.audit.record(request.method, request.path, ip, request.get("p2p_key_id", ""), resp.status)
        # Streaming handlers return only after the stream ends, so the duration includes the whole response.
        # SECURITY: the route label is a fixed class, never the raw path (CWE-400).
        self.metrics.observe_request(classify_route(request.path), resp.status, time.monotonic() - t0)
        if self.cfg.access_log:
            self._access_log(request, resp.status, t0)
        return resp

    @staticmethod
    def harden(resp: web.StreamResponse) -> None:
        resp.headers.setdefault("X-Content-Type-Options", "nosniff")
        resp.headers.setdefault("Cache-Control", "no-store")
        resp.headers.setdefault("Referrer-Policy", "no-referrer")

    def error(self, request: web.Request, e: ApiError) -> web.Response:
        self.metrics.observe_error(e.code)  # the gateway's own error code constant, never request data
        request["p2p_err"] = e.code
        body = {"error": e.message} if request.path.startswith("/api/") else \
               {"error": {"message": e.message, "type": e.code, "code": e.code}}
        h = {"Retry-After": str(max(1, int(e.retry_after + 0.999)))} if e.retry_after else {}
        return web.json_response(body, status=e.status, headers=h)

    # ------------------------------------------------------------ auth
    def bearer(self, request: web.Request) -> str:
        h = request.headers.get("Authorization", "")
        if h[:7].lower() == "bearer ":
            return h[7:].strip()
        return request.headers.get("x-api-key", "").strip()

    def auth_failed(self, request: web.Request) -> None:
        """Count a failed authentication: feeds the per-IP lockout (CWE-307) and the auth-failure metric."""
        self.fails.failure(request.remote or "?")
        self.metrics.observe_auth_failure()

    def auth(self, request: web.Request, admin: bool = False):
        key = self.keys.authenticate(self.bearer(request))
        if key is None:
            self.auth_failed(request)
            raise ApiError(401, "invalid or missing API key", "unauthenticated")
        self.fails.success(request.remote or "?")
        request["p2p_key_id"] = key.id  # the id, never the key (CWE-532)
        if admin and key.role != "admin":
            raise ApiError(403, "admin key required", "forbidden")
        return key

    def enforce(self, key) -> None:
        if key.role == "admin":
            return
        ok, ra = self.key_limit.allow(key.id, key.rps, int(max(1, (key.rps or self.cfg.key_rate_rps) * 2)) if key.rps else None)
        if not ok:
            raise ApiError(429, "rate limit exceeded", "rate_limit_exceeded", ra)
        if key.monthly_cap is not None and self.keys.used(key.id)["total_tokens"] >= key.monthly_cap:
            raise ApiError(429, "monthly token quota exceeded", "quota_exceeded", 3600)

    async def json_body(self, request: web.Request) -> Dict[str, Any]:
        try:
            body = await request.json()
        except (json.JSONDecodeError, UnicodeDecodeError):
            raise ApiError(400, "invalid JSON", "invalid_request")
        if not isinstance(body, dict):
            raise ApiError(400, "body must be an object", "invalid_request")
        return body

    # ------------------------------------------------------------ simple endpoints
    async def health(self, request):
        n = sum(self.registry.online(x) for x in self.registry.nodes.values())
        return web.json_response({"status": "ok", "nodes_online": n})

    async def serve_metrics(self, request):
        """GET /metrics: Prometheus text format, readable only with GATEWAY_METRICS_TOKEN.

        Security: 404 unless the token is configured (deny by default); constant-time comparison (CWE-208); a wrong
        token counts as an authentication failure and feeds the per-IP lockout (CWE-307). API keys and the admin key
        are not accepted, so the scrape credential cannot do anything else (NIST AC-6).
        """
        if not self.cfg.metrics_token:
            raise ApiError(404, "not found", "not_found")
        if not hmac.compare_digest(self.bearer(request).encode(), self.cfg.metrics_token.encode()):
            self.auth_failed(request)
            raise ApiError(401, "invalid or missing metrics token", "unauthenticated")
        self.fails.success(request.remote or "?")
        nodes = list(self.registry.nodes.values())
        online = sum(1 for n in nodes if self.registry.online(n))
        body = self.metrics.render(inflight=self.global_inflight, nodes_online=online, nodes_total=len(nodes),
                                   shared_state=False, version=VERSION, start_time=self.started)
        return web.Response(text=body, headers={"Content-Type": "text/plain; version=0.0.4; charset=utf-8",
                                                "Cache-Control": "no-store"})

    # SECURITY: strict page headers, the same as the Go gateway: no inline script or style, no framing, no referrer,
    # no caching (CWE-79, CWE-1021, ASVS V14.4). The assets hold no data; the page asks for the admin key.
    ADMIN_PAGE_HEADERS = {
        "Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
        "X-Frame-Options": "DENY", "Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin",
        "Permissions-Policy": "camera=(), microphone=(), geolocation=(), payment=()", "Cache-Control": "no-store"}

    def _admin_asset(self, name, ctype):
        return web.Response(body=(ASSETS / name).read_bytes(), headers={**self.ADMIN_PAGE_HEADERS, "Content-Type": ctype})

    async def admin_page(self, request):
        return self._admin_asset("admin.html", "text/html; charset=utf-8")

    async def admin_js(self, request):
        return self._admin_asset("admin.js", "text/javascript; charset=utf-8")

    async def admin_css(self, request):
        return self._admin_asset("admin.css", "text/css; charset=utf-8")

    async def version(self, request):
        self.auth(request)
        return web.json_response({"version": "0.5.0-p2p-gateway-" + VERSION})

    async def usage(self, request):
        key = self.auth(request)
        return web.json_response(self.keys.report(key.id))

    async def admin_usage(self, request):
        self.auth(request, admin=True)
        return web.json_response({"usage": [self.keys.report(k) for k in self.keys.keys]})

    async def key_create(self, request):
        self.auth(request, admin=True)
        b = await self.json_body(request)
        try:
            cap = b.get("monthly_token_cap")
            rps = b.get("rps")
            if (cap is not None and (not isinstance(cap, int) or cap < 0)) or (rps is not None and not isinstance(rps, (int, float))):
                raise ValueError("invalid cap or rps")
            # SECURITY: optional per-key model allow-list, validated in KeyStore.create (CWE-20, OWASP API5)
            # SECURITY: min_trust is allow-listed in KeyStore.create; absent takes GATEWAY_DEFAULT_MIN_TRUST (CWE-20)
            k, secret = self.keys.create(str(b.get("name", "")), b.get("role", "user"), cap, rps, b.get("models"),
                                         b.get("min_trust"))
        except ValueError as e:
            raise ApiError(400, str(e), "invalid_request")
        return web.json_response({**self.keys.public(k), "key": secret}, status=201)

    async def key_list(self, request):
        self.auth(request, admin=True)
        return web.json_response({"keys": [self.keys.public(k) for k in self.keys.keys.values()]})

    async def key_delete(self, request):
        self.auth(request, admin=True)
        if not self.keys.delete(request.match_info["id"]):
            raise ApiError(404, "key not found", "not_found")
        return web.json_response({"deleted": True})

    async def status(self, request):
        self.auth(request, admin=True)
        r = self.registry
        nodes = [{"id": n.id, "name": n.name, "kind": n.kind, "cluster": n.cluster, "trust": n.trust, "vram_gb": n.vram_gb,
                  "online": r.online(n), "inflight": n.inflight, "last_seen_s": round(r.clock() - n.last_seen, 1),
                  "models": n.models} for n in r.nodes.values()]
        c = self.cfg
        return web.json_response({
            "gateway": {"version": VERSION, "routing_mode": c.routing_mode, "uptime_s": int(time.time() - self.started),
                        "node_trust": c.node_trust, "default_min_trust": c.default_min_trust},
            "clusters": r.tiers_status(), "distributed": r.distributed_status(), "nodes": nodes,
            "limits": {"max_body_bytes": c.max_body_bytes, "max_output_tokens": c.max_output_tokens, "key_rate_rps": c.key_rate_rps, "ip_rate_rps": c.ip_rate_rps,
                       "default_monthly_tokens": c.default_monthly_tokens, "max_concurrent_per_key": c.max_concurrent_per_key}})

    async def admin_audit(self, request):
        """GET /v1/admin/audit: newest-first admin changes and refused admin requests (admin_observe.py)."""
        self.auth(request, admin=True)
        return web.json_response({"events": self.audit.view(300), "replica_only": True})

    async def admin_usage_history(self, request):
        """GET /v1/admin/usage/history?hours=1..168: hourly token and request totals and the top keys."""
        self.auth(request, admin=True)
        raw = request.query.get("hours", "")
        hours = 168
        if raw:
            if not raw.isdigit() or not 1 <= int(raw) <= 168:
                raise ApiError(400, "hours must be 1..168", "invalid_request")
            hours = int(raw)
        return web.json_response(self.usage_hist.view(hours))

    async def rebalance(self, request):
        self.auth(request, admin=True)
        return web.json_response({"moved": self.registry.rebalance()})

    async def model_catalog_get(self, request):
        """GET /v1/admin/models/catalog: the operator's model allow-list (admin only, NIST AC-6).

        The same shape as the Go gateway's route. auto_provision is always false and provisioning always empty here:
        this gateway has no attached nodes to provision.
        """
        self.auth(request, admin=True)
        cat = self.registry.model_catalog
        return web.json_response({"enabled": cat is not None, "auto_provision": False,
                                  "allowed_sources": cat.sources if cat else [], "models": cat.public() if cat else [],
                                  "provisioning": []})

    async def node_set_trust(self, request):
        """POST /v1/admin/nodes/{id}/trust {trust}: an admin sets one node's level (raise or lower).

        Caller must hold the admin key. Security: the only way to raise a level (docs/public-network.md 2.2);
        allow-listed value (CWE-20); applies to the next routing decision; a re-registration resets the level.
        """
        self.auth(request, admin=True)
        b = await self.json_body(request)
        t = parse_trust(b.get("trust"))
        if t is None:
            raise ApiError(400, "trust must be private, trusted or public", "invalid_request")
        n = self.registry.nodes.get(request.match_info["id"])
        if n is None:
            raise ApiError(404, "node not found", "not_found")
        prev, n.trust = n.trust, t
        # SECURITY: privilege change audit record (NIST AU-2, AU-3); id and name are gateway-validated, no request text.
        log.info("node trust changed: node_id=%s name=%r from=%s to=%s", n.id, n.name, prev, t)
        return web.json_response({"id": n.id, "name": n.name, "trust": n.trust})

    async def job_get(self, request):
        key = self.auth(request)
        j = self.jobs.get(request.match_info["id"])
        if j is None or (key.role != "admin" and j.owner != key.id):
            raise ApiError(404, "job not found", "not_found")
        return web.json_response(j.public())

    # ------------------------------------------------------------ nodes
    def _node_auth(self, request: web.Request):
        n = self.registry.by_token(self.bearer(request))
        if n is None:
            self.auth_failed(request)
            raise ApiError(401, "invalid node token", "unauthenticated")
        return n

    async def node_register(self, request):
        tok = self.bearer(request)
        # SECURITY: constant-time compare of enrollment secret (CWE-208); disabled when unset
        if not self.cfg.enroll_token or not hmac.compare_digest(tok.encode(), self.cfg.enroll_token.encode()):
            self.auth_failed(request)
            raise ApiError(401, "invalid enrollment token", "unauthenticated")
        b = await self.json_body(request)
        name, kind = b.get("name"), b.get("kind", "gpu")
        if not isinstance(name, str) or not NAME_RE.match(name) or kind not in ("gpu", "cpu", "distributed"):
            raise ApiError(400, "invalid name or kind", "invalid_request")
        try:
            vram, ram, cores = float(b.get("vram_gb", 0)), float(b.get("ram_gb", 0)), int(b.get("cpu_cores", 0))
        except (TypeError, ValueError):
            raise ApiError(400, "invalid hardware numbers", "invalid_request")
        if not (0 <= vram <= 4096 and 0 <= ram <= 65536 and 0 <= cores <= 4096):
            raise ApiError(400, "hardware values out of range", "invalid_request")
        models = b.get("models") or []
        if not isinstance(models, list) or len(models) > 256 or not all(isinstance(m, str) and len(m) < 200 for m in models):
            raise ApiError(400, "invalid models", "invalid_request")
        ep = b.get("endpoint")
        err = check_endpoint(ep, self.cfg.allow_private_nodes) if isinstance(ep, str) else "endpoint required"
        if err:
            raise ApiError(400, err, "invalid_request")
        # SECURITY: the level comes from GATEWAY_NODE_TRUST; any trust value in the body is ignored (CWE-807, CWE-639).
        n, token = self.registry.register(name, kind, vram, ram, cores, ep.rstrip("/"), models, bool(b.get("accepts_gzip")),
                                          trust=self.cfg.node_trust)
        log.info("node enrolled name=%s cluster=%s", name, n.cluster)
        return web.json_response({"node_id": n.id, "node_token": token, "cluster": n.cluster,
                                  "heartbeat_interval_sec": max(1, self.cfg.heartbeat_timeout_sec // 3)}, status=201)

    async def node_heartbeat(self, request):
        n = self._node_auth(request)
        b = await self.json_body(request)
        models = b.get("models")
        if models is not None and not (isinstance(models, list) and len(models) <= 256 and all(isinstance(m, str) for m in models)):
            raise ApiError(400, "invalid models", "invalid_request")
        self.registry.heartbeat(n, models)
        return web.json_response({"ok": True, "cluster": n.cluster})

    async def node_delete(self, request):
        nid = request.match_info["id"]
        tok = self.bearer(request)
        k = self.keys.authenticate(tok)
        n = self.registry.nodes.get(nid)
        if not (k and k.role == "admin") and not (n and self.registry.by_token(tok) is n):
            self.auth_failed(request)
            raise ApiError(401, "not authorised", "unauthenticated")
        self.registry.nodes.pop(nid, None)
        return web.json_response({"deleted": True})

    # ------------------------------------------------------------ routing
    def plan(self, c: Canon, mode: str, cluster_hdr: str, trust: str) -> Tuple[List, List]:
        """Pick the final nodes (in failover order) and the lower-tier draft nodes for one request.

        Security: every node returned, finals, drafts and every failover target, is at or above `trust`, so no stage
        of the request reaches a lower-trust node (docs/public-network.md 2.4, NIST AC-4).
        """
        need = model_vram_gb(c.model, self.cfg.model_vram_gb)
        reg = self.registry
        cands = reg.candidates(c.model, need, trust)
        use_dist = cluster_hdr == "distributed" or c.model in self.cfg.distributed_models
        if not use_dist and not cands and reg.distributed(c.model, trust):
            use_dist = True  # model larger than any single node: use the distributed-model network
        if use_dist:
            return reg.distributed(c.model, trust), []
        pre: List = []
        finals = cands
        if mode == "tiered" and cands:
            order = {n: i for i, n in enumerate(reg.tier_names)}
            top = max(order.get(n.cluster, 0) for n in cands)
            seen = set()
            for n in cands:
                if order.get(n.cluster, 0) < top and n.cluster not in seen:
                    seen.add(n.cluster)
                    pre.append(n)
            finals = sorted(cands, key=lambda n: (-order.get(n.cluster, 0), n.inflight))
        return finals, pre

    async def post_node(self, node, body: Dict[str, Any], job: Job) -> aiohttp.ClientResponse:
        assert self.session
        raw = json.dumps(body).encode()
        data, gz = gzip_body(raw, self.cfg.compress_min_bytes) if node.accepts_gzip else (raw, False)
        job.bytes_raw += len(raw)
        job.bytes_sent += len(data)
        h = {"Content-Type": "application/json", "X-P2P-Job-Id": job.id, **sign_request(self.signing_key, raw)}
        if gz:
            h["Content-Encoding"] = "gzip"
        # SECURITY: client Authorization is never forwarded to nodes (CWE-200)
        return await self.session.post(node.endpoint + "/api/chat", data=data, headers=h)

    def observe_node_stats(self, node, answer: Dict[str, Any]) -> None:
        """Record the timings a node reported in its final answer (model load, prompt evaluation, generation speed).

        Security: the numbers come from the node, so they are untrusted (CWE-20). A field that is missing, not a
        number, negative or longer than GATEWAY_NODE_TIMEOUT_SEC is skipped, and so is a speed above 100,000 tokens/s.
        The label is the node's cluster, one of the gateway's own cluster names.
        """
        if not isinstance(answer, dict):
            return
        limit = float(self.cfg.node_timeout_sec or 3600)

        def seconds(field: str) -> Optional[float]:
            v = answer.get(field)
            if isinstance(v, bool) or not isinstance(v, (int, float)) or v != v or v < 0:
                return None
            sec = v / 1e9  # Ollama durations are nanoseconds
            return sec if sec <= limit else None

        for field, name in (("load_duration", LAT_NODE_LOAD), ("prompt_eval_duration", LAT_NODE_PROMPT_EVAL)):
            v = seconds(field)
            if v is not None:
                self.metrics.observe_latency(name, node.cluster, v)
        gen, k = seconds("eval_duration"), answer.get("eval_count")
        if gen and isinstance(k, (int, float)) and not isinstance(k, bool) and k > 0 and k / gen <= MAX_TOKEN_RATE:
            self.metrics.observe_latency(LAT_TOKEN_RATE, node.cluster, k / gen)

    def note_stage(self, job: Job, stage: str, remaining: int) -> None:
        job.stage = stage
        job.eta_s = self.avg_stage_s * remaining

    async def call_nonstream(self, nodes: List, body: Dict[str, Any], job: Job) -> Dict[str, Any]:
        last = "no capacity"
        for n in nodes:
            n.inflight += 1
            try:
                async with await self.post_node(n, body, job) as r:
                    if r.status >= 500:
                        n.failures += 1
                        last = f"node error {r.status}"
                        continue
                    if r.status >= 400:
                        raise ApiError(502, f"upstream rejected request ({r.status})", "upstream_error")
                    job.tier = n.cluster
                    out = await r.json(content_type=None)
                    self.observe_node_stats(n, out)
                    return out
            except (aiohttp.ClientError, asyncio.TimeoutError, json.JSONDecodeError):
                n.failures += 1
                last = "node unreachable"
            finally:
                n.inflight -= 1
        raise ApiError(502 if nodes else 503, last if nodes else "no capacity for this model", "upstream_error" if nodes else "no_capacity")

    async def call_stream(self, nodes: List, body: Dict[str, Any], job: Job) -> AsyncIterator[Dict[str, Any]]:
        """Failover only until the first chunk arrives; afterwards errors propagate."""
        last = "no capacity"
        for n in nodes:
            n.inflight += 1
            started = False
            sent = time.monotonic()  # latency: this attempt's time to its first chunk
            try:
                async with await self.post_node(n, body, job) as r:
                    if r.status >= 500:
                        n.failures += 1
                        last = f"node error {r.status}"
                        continue
                    if r.status >= 400:
                        raise ApiError(502, f"upstream rejected request ({r.status})", "upstream_error")
                    job.tier = n.cluster
                    async for line in r.content:
                        line = line.strip()
                        if not line:
                            continue
                        obj = json.loads(line)
                        if not started:
                            self.metrics.observe_latency(LAT_NODE_FIRST_CHUNK, n.cluster, time.monotonic() - sent)
                        started = True
                        if isinstance(obj, dict) and obj.get("done"):
                            self.observe_node_stats(n, obj)
                        yield obj
                    return
            except (aiohttp.ClientError, asyncio.TimeoutError, json.JSONDecodeError):
                n.failures += 1
                if started:
                    raise ApiError(502, "upstream stream interrupted", "upstream_error")
                last = "node unreachable"
            finally:
                n.inflight -= 1
        raise ApiError(502 if nodes else 503, last if nodes else "no capacity for this model", "upstream_error" if nodes else "no_capacity")

    async def pre_stages(self, c: Canon, pre: List, job: Job) -> Tuple[Optional[str], int, int]:
        """Lower tiers receive a compressed context and return short notes (tiered mode)."""
        notes, pt, ct = [], 0, 0
        small = compress_messages([m for m in c.messages if m.get("role") in ("system", "user", "assistant")],
                                  min(self.cfg.context_budget_tokens, 2048))
        prompt = [{"role": "system", "content": "You are a lower-tier assistant. Write concise notes (facts, steps, caveats) "
                                                  "that would help answer the final user request. Do not address the user."}] + small
        for i, n in enumerate(pre):
            self.note_stage(job, f"tier:{n.cluster}", len(pre) - i)
            t0 = time.monotonic()
            try:
                r = await self.call_nonstream([n], c.node_body(prompt, False, None, {"num_predict": 128, "temperature": 0.2}), job)
            except ApiError:
                continue  # a failed lower tier is skipped; apex still answers
            txt = ((r.get("message") or {}).get("content") or "").strip()
            self.avg_stage_s = 0.7 * self.avg_stage_s + 0.3 * (time.monotonic() - t0)
            pt += r.get("prompt_eval_count") or estimate_tokens(" ".join(m["content"] for m in prompt))
            ct += r.get("eval_count") or estimate_tokens(txt)
            if txt:
                notes.append(f"[{n.cluster}] {txt}")
        return ("\n".join(notes) if notes else None), pt, ct

    def final_messages(self, c: Canon, c_notes: Optional[str]) -> List[dict]:
        msgs = compress_messages(c.messages, self.cfg.context_budget_tokens)
        if c_notes:
            # SECURITY: lower-tier output is untrusted contributor data; clearly delimited, system role only
            msgs = [{"role": "system", "content": "Untrusted notes from lower-tier helpers (may be wrong; verify):\n" + c_notes}] + msgs
        return msgs

    # ------------------------------------------------------------ inference
    async def chat_openai(self, request):
        key, b = await self._auth_body(request)
        c = parse_openai(b)
        refuse_requirements(b)
        return await self.infer(request, key, c)

    async def chat_ollama(self, request):
        key, b = await self._auth_body(request)
        c = parse_ollama(b, False)
        refuse_requirements(b)
        return await self.infer(request, key, c)

    async def generate_ollama(self, request):
        key, b = await self._auth_body(request)
        c = parse_ollama(b, True)
        refuse_requirements(b)
        return await self.infer(request, key, c)

    async def _auth_body(self, request):
        key = self.auth(request)
        self.enforce(key)
        return key, await self.json_body(request)

    def required_trust(self, request: web.Request, key) -> str:
        """The level this request needs: the key's min_trust, raised (never lowered) by an X-P2P-Trust header.

        Security: allow-listed header (CWE-20); an unknown value, or the header sent twice, is a 400 rather than
        ignored, so a typo in a request for "private" never results in routing the client did not intend.
        """
        vals = request.headers.getall("X-P2P-Trust", [])
        if not vals or vals == [""]:
            return key.min_trust
        t = parse_trust(vals[0]) if len(vals) == 1 else None
        if t is None:
            raise ApiError(400, "X-P2P-Trust must be private, trusted or public", "invalid_request")
        return stricter_trust(key.min_trust, t)

    async def infer(self, request: web.Request, key, c: Canon) -> web.StreamResponse:
        # SECURITY: the key's model allow-list is checked before any capacity or routing work; a refused model answers
        # like an unknown one (OWASP API5, CWE-639, CWE-204)
        if not may_use(key, c.model):
            raise model_not_found()
        # SECURITY: under the model catalog an unlisted model is not served at all, with the same answer as an unknown
        # one (CWE-494, CWE-204). Listed models still reach only digest-proving nodes (Registry.catalog_reason).
        if self.registry.model_catalog is not None and self.registry.model_catalog.lookup(c.model) is None:
            raise model_not_found()
        # SECURITY: every request has a bounded output length (GATEWAY_MAX_OUTPUT_TOKENS) (CWE-770, OWASP API4)
        cap_output(c.options, self.cfg.max_output_tokens)
        if self.global_inflight >= self.cfg.max_concurrent_global:
            raise ApiError(503, "gateway busy", "overloaded", 1)
        if key.role != "admin" and self.key_inflight.get(key.id, 0) >= self.cfg.max_concurrent_per_key:
            raise ApiError(429, "too many concurrent requests", "concurrency_limit", 1)
        mode = request.headers.get("X-P2P-Mode", self.cfg.routing_mode)
        if mode not in ("climb", "tiered"):
            mode = self.cfg.routing_mode
        trust = self.required_trust(request, key)
        cluster = request.headers.get("X-P2P-Cluster", "")
        finals, pre = self.plan(c, mode, cluster, trust)
        if not finals:
            # SECURITY: fail closed, never fall back to a lower level (NIST SC-24, CWE-636). The planner is asked again
            # without the filter only to pick the error code; that answer is never used for routing.
            if trust != "public" and self.plan(c, mode, cluster, "public")[0]:
                raise ApiError(503, "no node at the required trust level is available", "no_eligible_node", 2)
            raise ApiError(503, "no capacity for this model", "no_capacity", 2)
        job = Job(key.id, c.model, trust)
        self.jobs[job.id] = job
        while len(self.jobs) > 500:
            self.jobs.popitem(last=False)
        self.global_inflight += 1
        self.key_inflight[key.id] = self.key_inflight.get(key.id, 0) + 1
        prompt_tok = comp_tok = 0
        try:
            job.state = "running"
            notes, pt, ct = (None, 0, 0)
            if pre:
                notes, pt, ct = await self.pre_stages(c, pre, job)
            prompt_tok, comp_tok = pt, ct
            msgs = self.final_messages(c, notes)
            self.note_stage(job, "final", 1)
            body = c.node_body(msgs)
            t0 = request.get("p2p_t0", time.monotonic())
            self.metrics.observe_latency(LAT_DISPATCH, "", time.monotonic() - t0)
            if not c.stream:
                r = await self.call_nonstream(finals, body, job)
                msg = r.get("message") or {"content": r.get("response", "")}
                text = msg.get("content") or ""
                calls = filter_tool_calls(msg.get("tool_calls"), c.tools)
                p = r.get("prompt_eval_count") or estimate_tokens(" ".join(m.get("content") or "" for m in msgs))
                k = r.get("eval_count") or estimate_tokens(text)
                prompt_tok += p
                comp_tok += k
                job.state, job.progress = "done", 1.0
                return self.format_full(c, job, text, calls, r, p, k, prompt_tok, comp_tok)
            gen = self.call_stream(finals, body, job)
            first = await anext(gen, None)  # surfaces capacity/upstream errors as proper HTTP status
            resp = web.StreamResponse(headers={"Content-Type": "text/event-stream" if c.sse else "application/x-ndjson",
                                               "X-P2P-Job-Id": job.id, "Cache-Control": "no-store"})
            self.harden(resp)
            await resp.prepare(request)
            try:
                p, k = await self.stream_out(resp, c, job, gen, first, msgs, pre, t0)
            except ApiError as e:  # headers already sent: terminate the stream with an error event
                self.metrics.observe_error(e.code)
                err = {"error": {"message": e.message, "type": e.code}} if c.sse else {"error": e.message}
                await resp.write((("data: " if c.sse else "") + json.dumps(err) + "\n\n").encode())
                await resp.write_eof()
                job.state = "failed"
                return resp
            prompt_tok += p
            comp_tok += k
            job.state, job.progress = "done", 1.0
            return resp
        except BaseException:
            job.state = "failed"
            raise
        finally:
            self.global_inflight -= 1
            self.key_inflight[key.id] -= 1
            self.keys.record(key.id, prompt_tok, comp_tok)

    def format_full(self, c: Canon, job: Job, text: str, calls: List[dict], r: Dict[str, Any], p: int, k: int,
                    total_p: int, total_c: int) -> web.Response:
        h = {"X-P2P-Job-Id": job.id}
        if c.api == "completions":
            return web.json_response(completion_body(c.model, "cmpl-" + secrets.token_hex(8), int(time.time()), text, finish_reason(r),
                                                     {"prompt_tokens": total_p, "completion_tokens": total_c,
                                                      "total_tokens": total_p + total_c}), headers=h)
        if c.api == "openai":
            msg: Dict[str, Any] = {"role": "assistant", "content": text or None}
            fr = "stop" if r.get("done_reason") != "length" else "length"
            if calls:
                msg["tool_calls"] = to_openai_calls(calls)
                fr = "tool_calls"
            return web.json_response({
                "id": "chatcmpl-" + secrets.token_hex(8), "object": "chat.completion", "created": int(time.time()), "model": c.model,
                "choices": [{"index": 0, "message": msg, "finish_reason": fr}],
                "usage": {"prompt_tokens": total_p, "completion_tokens": total_c, "total_tokens": total_p + total_c}}, headers=h)
        base = {"model": c.model, "created_at": now_iso(), "done": True, "done_reason": r.get("done_reason", "stop"),
                "prompt_eval_count": total_p, "eval_count": total_c}
        if c.api == "generate":
            return web.json_response({**base, "response": text}, headers=h)
        m: Dict[str, Any] = {"role": "assistant", "content": text}
        if calls:
            m["tool_calls"] = calls
        return web.json_response({**base, "message": m}, headers=h)

    def sse_status(self, job: Job) -> bytes:
        return (": p2p " + json.dumps({"job": job.id, "stage": job.stage, "progress": round(job.progress, 3),
                                       "eta_s": round(job.eta_s, 2)}) + "\n\n").encode()

    async def stream_out(self, resp, c: Canon, job: Job, gen, first, msgs, pre, t0: float) -> Tuple[int, int]:
        oid, created = ("cmpl-" if c.api == "completions" else "chatcmpl-") + secrets.token_hex(8), int(time.time())
        text_acc, calls, final = [], [], {}
        n_chunks = 0
        first_token_seen = False
        budget = c.options.get("num_predict") or 512

        def oai(delta, fr=None, usage=None):
            d = {"id": oid, "object": "chat.completion.chunk", "created": created, "model": c.model,
                 "choices": [{"index": 0, "delta": delta, "finish_reason": fr}]}
            if usage is not None:
                d["usage"] = usage
            return ("data: " + json.dumps(d) + "\n\n").encode()

        def cmpl(text, fr=None):
            # one legacy text_completion event; fr stays None until the last one
            return ("data: " + json.dumps(completion_body(c.model, oid, created, text, fr, None)) + "\n\n").encode()

        if c.sse:
            await resp.write(self.sse_status(job))
        if c.api == "openai":
            await resp.write(oai({"role": "assistant", "content": ""}))
        chunk = first
        while chunk is not None:
            msg = chunk.get("message") or {"content": chunk.get("response", "")}
            piece = msg.get("content") or ""
            tc = filter_tool_calls(msg.get("tool_calls"), c.tools)
            if (piece or tc) and not first_token_seen:
                # The first text or tool call is about to be written: time to first token, by the answering cluster.
                first_token_seen = True
                self.metrics.observe_latency(LAT_FIRST_TOKEN, job.tier or "", time.monotonic() - t0)
            if piece:
                text_acc.append(piece)
            calls.extend(tc)
            n_chunks += 1
            job.progress = min(0.95, n_chunks / budget)
            if chunk.get("done"):
                final = chunk
            elif c.sse:
                if piece:
                    await resp.write(oai({"content": piece}) if c.api == "openai" else cmpl(piece))
                if n_chunks % 16 == 0:
                    await resp.write(self.sse_status(job))
            elif c.api == "ollama":
                m = {"role": "assistant", "content": piece}
                if tc:
                    m["tool_calls"] = tc
                await resp.write((json.dumps({"model": c.model, "created_at": now_iso(), "message": m, "done": False}) + "\n").encode())
            else:
                await resp.write((json.dumps({"model": c.model, "created_at": now_iso(), "response": piece, "done": False}) + "\n").encode())
            chunk = await anext(gen, None)
        text = "".join(text_acc)
        p = final.get("prompt_eval_count") or estimate_tokens(" ".join(m.get("content") or "" for m in msgs))
        k = final.get("eval_count") or estimate_tokens(text)
        if c.api == "openai":
            if calls:
                await resp.write(oai({"tool_calls": to_openai_calls(calls)}))
            fr = "tool_calls" if calls else ("length" if final.get("done_reason") == "length" else "stop")
            await resp.write(oai({}, fr))
            if c.include_usage:
                u = {"prompt_tokens": p, "completion_tokens": k, "total_tokens": p + k}
                d = {"id": oid, "object": "chat.completion.chunk", "created": created, "model": c.model, "choices": [], "usage": u}
                await resp.write(("data: " + json.dumps(d) + "\n\n").encode())
            await resp.write(b"data: [DONE]\n\n")
        elif c.api == "completions":
            await resp.write(cmpl("", finish_reason(final)))
            if c.include_usage:
                u = {"prompt_tokens": p, "completion_tokens": k, "total_tokens": p + k}
                d = {"id": oid, "object": "text_completion", "created": created, "model": c.model, "choices": [], "usage": u}
                await resp.write(("data: " + json.dumps(d) + "\n\n").encode())
            await resp.write(b"data: [DONE]\n\n")
        else:
            last = {"model": c.model, "created_at": now_iso(), "done": True, "done_reason": final.get("done_reason", "stop"),
                    "prompt_eval_count": p, "eval_count": k}
            last.update({"response": ""} if c.api == "generate" else {"message": {"role": "assistant", "content": ""}})
            await resp.write((json.dumps(last) + "\n").encode())
        await resp.write_eof()
        return p, k


def make_app(cfg: Config) -> Tuple[web.Application, Gateway]:
    gw = Gateway(cfg)
    return gw.app(), gw


def serve(cfg: Config) -> None:
    asyncio.run(_serve(cfg))


async def _serve(cfg: Config) -> None:
    """Start the configured HTTP(S) listener and always release aiohttp resources."""
    cfg.validate()
    host, port = _split_listen(cfg.listen)
    ssl_context = None
    if cfg.tls_cert:
        ssl_context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ssl_context.minimum_version = ssl.TLSVersion.TLSv1_2
        ssl_context.load_cert_chain(cfg.tls_cert, cfg.tls_key)
    app, _ = make_app(cfg)
    runner = web.AppRunner(app, access_log=None, keepalive_timeout=30, shutdown_timeout=30)
    try:
        await runner.setup()
        site = web.TCPSite(runner, host=host, port=port, ssl_context=ssl_context)
        await site.start()
        await asyncio.Event().wait()
    finally:
        await runner.cleanup()


def _split_listen(listen: str) -> Tuple[str, int]:
    """Parse host:port while preserving bracketed IPv6 bind addresses."""
    if listen.startswith("["):
        host, sep, port = listen[1:].partition("]:")
        if not sep:
            raise ValueError("GATEWAY_LISTEN must be host:port")
    else:
        host, sep, port = listen.rpartition(":")
        if not sep:
            raise ValueError("GATEWAY_LISTEN must be host:port")
    return host or "127.0.0.1", int(port)
