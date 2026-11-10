"""Core building blocks: rate limiting, API keys, metering, compression, node registry, validation, trust levels.

Security controls: CWE-770 (resource exhaustion -> token buckets, caps), CWE-307 (auth lockout),
CWE-918 (SSRF -> endpoint validation), CWE-208 (constant-time compares), ASVS V2/V4/V11, NIST SC-5, IA-5.
Trust levels (docs/features/gateway-trust-levels.md): a node's level is set by the gateway, never by the node
(CWE-807), and routing only uses nodes at or above the level a request needs (NIST AC-4, SC-24 fail closed).
Model catalog (model_catalog.py, GATEWAY_MODEL_CATALOG_FILE): under a catalog, Registry.catalog_reason keeps every
unlisted model and every node that does not prove the pinned digest out of routing (CWE-494, CWE-345).
Pure stdlib; no I/O except optional state file persistence.
"""
from __future__ import annotations

import gzip
import hashlib
import hmac
import ipaddress
import json
import logging
import math
import os
import re
import secrets
import threading
import time
import urllib.parse
from dataclasses import dataclass, field
from typing import Any, Callable, Dict, List, Optional, Tuple

from .model_catalog import ModelCatalog, model_key

Clock = Callable[[], float]


# ---------------------------------------------------------------- rate limiting
class TokenBucket:
    """Classic token bucket. `allow()` returns (ok, retry_after_seconds)."""

    def __init__(self, rate: float, burst: int, clock: Clock = time.monotonic):
        self.rate, self.burst, self.clock = rate, float(burst), clock
        self.tokens, self.last = float(burst), clock()

    def allow(self, cost: float = 1.0) -> Tuple[bool, float]:
        now = self.clock()
        self.tokens = min(self.burst, self.tokens + (now - self.last) * self.rate)
        self.last = now
        if self.tokens >= cost:
            self.tokens -= cost
            return True, 0.0
        return False, (cost - self.tokens) / self.rate if self.rate > 0 else 3600.0


class RateLimiter:
    """Keyed buckets with bounded memory (SECURITY: attacker cannot grow the map unboundedly, CWE-400)."""

    def __init__(self, rate: float, burst: int, clock: Clock = time.monotonic, max_keys: int = 50000):
        self.rate, self.burst, self.clock, self.max_keys = rate, burst, clock, max_keys
        self.buckets: Dict[str, TokenBucket] = {}

    def allow(self, key: str, rate: Optional[float] = None, burst: Optional[int] = None) -> Tuple[bool, float]:
        b = self.buckets.get(key)
        if b is None:
            if len(self.buckets) >= self.max_keys:
                self._evict()
            b = self.buckets[key] = TokenBucket(rate or self.rate, burst or self.burst, self.clock)
        return b.allow()

    def _evict(self) -> None:
        # drop buckets that have refilled completely (idle clients)
        now = self.clock()
        for k in [k for k, b in self.buckets.items() if b.tokens + (now - b.last) * b.rate >= b.burst]:
            del self.buckets[k]
        if len(self.buckets) >= self.max_keys:
            self.buckets.clear()


class AuthFailTracker:
    """Lock an IP out after `limit` failures inside `window` seconds (CWE-307)."""

    def __init__(self, limit: int, window: float = 60.0, lockout: float = 60.0, clock: Clock = time.monotonic):
        self.limit, self.window, self.lockout, self.clock = limit, window, lockout, clock
        self.fails: Dict[str, List[float]] = {}
        self.locked: Dict[str, float] = {}

    def locked_for(self, ip: str) -> float:
        until = self.locked.get(ip, 0.0)
        now = self.clock()
        if until > now:
            return until - now
        self.locked.pop(ip, None)
        return 0.0

    def failure(self, ip: str) -> None:
        now = self.clock()
        if len(self.fails) > 50000:
            self.fails.clear()
        lst = [t for t in self.fails.get(ip, []) if now - t < self.window] + [now]
        self.fails[ip] = lst
        if len(lst) >= self.limit:
            self.locked[ip] = now + self.lockout
            self.fails.pop(ip, None)

    def success(self, ip: str) -> None:
        self.fails.pop(ip, None)


# ---------------------------------------------------------------- tokens & metering
def estimate_tokens(text: str) -> int:
    return math.ceil(len(text) / 4) if text else 0


def month_key(ts: Optional[float] = None) -> str:
    return time.strftime("%Y-%m", time.gmtime(ts if ts is not None else time.time()))


def sha256_hex(b: bytes | str) -> str:
    return hashlib.sha256(b.encode() if isinstance(b, str) else b).hexdigest()


# ---------------------------------------------------------------- trust levels
# Who may see a request: "private" (operator only) > "trusted" (approved contributors) > "public" (anyone).
TRUST_LEVELS = ("public", "trusted", "private")  # ascending order of trust


def parse_trust(v: Any) -> Optional[str]:
    """Allow-list parse (CWE-20): the level, or None for anything else (no case folding or trimming)."""
    return v if isinstance(v, str) and v in TRUST_LEVELS else None


def meets_trust(node: str, required: str) -> bool:
    """True when a node at level `node` may serve a request that needs `required`. Unknown levels never match."""
    return node in TRUST_LEVELS and required in TRUST_LEVELS and TRUST_LEVELS.index(node) >= TRUST_LEVELS.index(required)


def stricter_trust(a: str, b: str) -> str:
    """The stricter of two requirements: a request header can only raise a key's level, never lower it."""
    return a if TRUST_LEVELS.index(a) >= TRUST_LEVELS.index(b) else b


@dataclass
class ApiKey:
    id: str
    name: str
    role: str  # "admin" | "user"
    hash: str
    monthly_cap: Optional[int] = None  # None => unlimited (admin)
    rps: Optional[float] = None
    created: float = field(default_factory=time.time)
    # Model allow-list (see may_use): None or empty means every model. Admin keys are never limited.
    models: Optional[List[str]] = None
    # Lowest node level this key's requests may use (docs/public-network.md 2.3). KeyStore always sets it; the
    # default is the strictest level so a key built without one fails closed.
    min_trust: str = "private"


# ---------------------------------------------------------------- model allow-lists
# Accepted model names: Ollama names (llama3.2:1b, hf.co/org/x:Q4_K_M) without spaces, quotes or control characters.
MODEL_NAME_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}$")
MAX_KEY_MODELS = 64


def valid_model_scope(models: Any) -> Optional[str]:
    """Validate a key's model allow-list; return an error string, or None when valid.

    Entries are model names, or prefixes ending in "*" ("llama3*"; "*" alone allows everything).
    Security: entries match the model-name pattern so no control characters reach logs or JSON (CWE-20,
    CWE-117); at most 64 entries (CWE-770).
    """
    if models is None:
        return None
    if not isinstance(models, list) or len(models) > MAX_KEY_MODELS:
        return "models must be a list of at most 64 model names"
    for m in models:
        if not isinstance(m, str) or (m != "*" and not MODEL_NAME_RE.match(m[:-1] if m.endswith("*") else m)):
            return "invalid model in models"
    return None


def model_base(m: str) -> str:
    """Drop a ":latest" tag, which Ollama treats as the same model."""
    return m[:-7] if m.endswith(":latest") else m


def may_use(key: Optional["ApiKey"], model: str) -> bool:
    """Whether key may list and use model.

    Security: the single entitlement check for the catalog and every inference route (OWASP API5, CWE-639);
    deny by default once a list is set. Admin keys and keys without a list may use every model.
    """
    if key is None:
        return False
    if key.role == "admin" or not key.models:
        return True
    b = model_base(model)
    for e in key.models:
        if e.endswith("*"):
            if model.startswith(e[:-1]):
                return True
        elif model_base(e) == b:
            return True
    return False


class KeyStore:
    """API keys (hash-only) + per-month usage. Thread-safe; optional JSON persistence."""

    def __init__(self, admin_key: str, default_cap: int, state_file: str = "", default_min_trust: str = "trusted"):
        """default_min_trust: GATEWAY_DEFAULT_MIN_TRUST, used for the root admin key, new keys without min_trust and
        stored keys written before trust levels existed."""
        self._lock = threading.Lock()
        self.default_cap = default_cap
        self.state_file = state_file
        self.default_min_trust = default_min_trust
        self.keys: Dict[str, ApiKey] = {}
        self.by_hash: Dict[str, str] = {}
        self.usage: Dict[str, Dict[str, Dict[str, int]]] = {}  # id -> month -> counters
        self.dirty = False
        self.hist = None  # UsageHistory for the admin charts (admin_observe.py), set by the server
        self._add(ApiKey("admin-root", "root", "admin", sha256_hex(admin_key), min_trust=default_min_trust))
        self._load()

    def _add(self, k: ApiKey) -> None:
        self.keys[k.id] = k
        self.by_hash[k.hash] = k.id

    def create(self, name: str, role: str = "user", cap: Optional[int] = None, rps: Optional[float] = None,
               models: Optional[List[str]] = None, min_trust: Any = None) -> Tuple[ApiKey, str]:
        if role not in ("user", "admin"):
            raise ValueError("role must be user or admin")
        if not re.fullmatch(r"[\w .@-]{1,64}", name or ""):
            raise ValueError("invalid name")
        err = valid_model_scope(models)  # SECURITY: validated allow-list (CWE-20)
        if err:
            raise ValueError(err)
        # SECURITY: allow-listed level (CWE-20); absent takes the operator's default, never the most permissive level.
        mt = self.default_min_trust if min_trust is None else parse_trust(min_trust)
        if mt is None:
            raise ValueError("min_trust must be private, trusted or public")
        secret = "p2p-" + secrets.token_urlsafe(32)  # SECURITY: CSPRNG, 256-bit (NIST SP 800-63B)
        key = ApiKey("k" + sha256_hex(secret)[:10], name, role, sha256_hex(secret),
                     None if role == "admin" else (cap if cap is not None else self.default_cap), rps,
                     models=list(models) if models else None, min_trust=mt)
        with self._lock:
            self._add(key)
            self.dirty = True
        return key, secret

    def delete(self, kid: str) -> bool:
        with self._lock:
            if kid == "admin-root" or kid not in self.keys:
                return False
            self.by_hash.pop(self.keys.pop(kid).hash, None)
            self.dirty = True
            return True

    def authenticate(self, token: str) -> Optional[ApiKey]:
        # SECURITY: lookup by SHA-256 digest: no timing oracle on the secret itself
        kid = self.by_hash.get(sha256_hex(token)) if token else None
        return self.keys.get(kid) if kid else None

    def record(self, kid: str, prompt: int, completion: int) -> None:
        if self.hist is not None:
            self.hist.add(kid, prompt + completion)
        with self._lock:
            m = self.usage.setdefault(kid, {}).setdefault(month_key(), {"prompt_tokens": 0, "completion_tokens": 0, "requests": 0})
            m["prompt_tokens"] += prompt
            m["completion_tokens"] += completion
            m["requests"] += 1
            self.dirty = True

    def used(self, kid: str) -> Dict[str, int]:
        m = self.usage.get(kid, {}).get(month_key(), {})
        p, c, r = m.get("prompt_tokens", 0), m.get("completion_tokens", 0), m.get("requests", 0)
        return {"prompt_tokens": p, "completion_tokens": c, "total_tokens": p + c, "requests": r}

    def report(self, kid: str) -> Dict[str, Any]:
        k = self.keys[kid]
        u = self.used(kid)
        cap = None if k.role == "admin" else k.monthly_cap
        return {"key_id": kid, "name": k.name, "role": k.role, "period": month_key(), **u,
                "monthly_cap": cap, "remaining": None if cap is None else max(0, cap - u["total_tokens"])}

    def public(self, k: ApiKey) -> Dict[str, Any]:
        return {"id": k.id, "name": k.name, "role": k.role, "monthly_cap": k.monthly_cap, "rps": k.rps,
                "models": list(k.models) if k.models else None, "min_trust": k.min_trust}

    def save(self) -> None:
        if not self.state_file or not self.dirty:
            return
        with self._lock:
            data = {"keys": [k.__dict__ for k in self.keys.values() if k.id != "admin-root"], "usage": self.usage}
            self.dirty = False
        tmp = self.state_file + ".tmp"
        # SECURITY: owner-only permissions; atomic replace (hashes only, never raw secrets)
        fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        with os.fdopen(fd, "w") as f:
            json.dump(data, f)
        os.replace(tmp, self.state_file)

    def _load(self) -> None:
        if not self.state_file or not os.path.exists(self.state_file):
            return
        with open(self.state_file) as f:
            data = json.load(f)
        for k in data.get("keys", []):
            if valid_model_scope(k.get("models")) is not None:
                # SECURITY: a malformed allow-list must not become "every model" (fail closed, CWE-636): the key
                # is skipped, so it does not authenticate.
                logging.getLogger("p2p-gateway").warning("skipping key %s in state file: invalid model allow-list",
                                                          str(k.get("id", "?"))[:16])
                continue
            # A key saved before trust levels (no min_trust) or with an unknown value (a hand-edited file) gets the
            # operator's default, so a bad file can never widen a key to public.
            k = {**k, "min_trust": parse_trust(k.get("min_trust")) or self.default_min_trust}
            self._add(ApiKey(**k))
        self.usage = data.get("usage", {})


# ---------------------------------------------------------------- compression
_WS = re.compile(r"[ \t]+")
_NL = re.compile(r"\n{3,}")


def compress_text(s: str) -> str:
    return _NL.sub("\n\n", _WS.sub(" ", s)).strip()


def msg_text(m: Dict[str, Any]) -> str:
    return m.get("content") or ""


def compress_messages(msgs: List[Dict[str, Any]], budget_tokens: int) -> List[Dict[str, Any]]:
    """Prompt compression: normalise whitespace, drop consecutive duplicates, trim oldest non-system turns."""
    out: List[Dict[str, Any]] = []
    for m in msgs:
        m = dict(m)
        if isinstance(m.get("content"), str):
            m["content"] = compress_text(m["content"])
        if out and out[-1].get("role") == m.get("role") and out[-1].get("content") == m.get("content") and not m.get("tool_calls"):
            continue
        out.append(m)
    total = sum(estimate_tokens(msg_text(m)) for m in out)
    i = 0
    while total > budget_tokens and i < len(out) - 1:
        if out[i].get("role") != "system":
            total -= estimate_tokens(msg_text(out[i]))
            out[i] = None  # type: ignore
        i += 1
    return [m for m in out if m is not None]


def gzip_body(data: bytes, min_bytes: int) -> Tuple[bytes, bool]:
    if len(data) < min_bytes:
        return data, False
    z = gzip.compress(data, 5)
    return (z, True) if len(z) < len(data) else (data, False)


# ---------------------------------------------------------------- validation
TOOL_NAME = re.compile(r"^[A-Za-z0-9_.-]{1,64}$")


def validate_tools(tools: Any) -> Optional[str]:
    """Return an error string, or None when valid. Tool definitions are data only; never executed here."""
    if tools is None:
        return None
    if not isinstance(tools, list) or len(tools) > 128:
        return "tools must be a list of at most 128 entries"
    for t in tools:
        fn = t.get("function") if isinstance(t, dict) and t.get("type", "function") == "function" else None
        if not isinstance(fn, dict) or not TOOL_NAME.match(str(fn.get("name", ""))):
            return "invalid tool definition"
        if len(json.dumps(t)) > 32768:
            return "tool definition too large"
    return None


def validate_messages(msgs: Any) -> Optional[str]:
    if not isinstance(msgs, list) or not msgs or len(msgs) > 4096:
        return "messages must be a non-empty list"
    for m in msgs:
        if not isinstance(m, dict) or m.get("role") not in ("system", "user", "assistant", "tool"):
            return "invalid message role"
        c = m.get("content")
        if c is not None and not isinstance(c, str):
            return "message content must be a string"
    return None


def filter_tool_calls(calls: Any, tools: Optional[List[dict]]) -> List[dict]:
    """SECURITY: drop model-emitted calls to functions the client did not declare (injection defence)."""
    allowed = {t["function"]["name"] for t in (tools or [])}
    return [c for c in (calls or []) if isinstance(c, dict) and c.get("function", {}).get("name") in allowed]


def model_vram_gb(model: str, overrides: Dict[str, float]) -> float:
    if model in overrides:
        return overrides[model]
    if model.endswith("-cloud") or ":cloud" in model:
        return 0.0
    m = re.search(r"(\d+(?:\.\d+)?)b", model.lower())
    return round(float(m.group(1)) * 0.6 + 1, 1) if m else 4.0


def check_endpoint(url: str, allow_private: bool) -> Optional[str]:
    """SSRF guard (CWE-918): http(s) only, no credentials, never link-local/metadata/unspecified."""
    try:
        u = urllib.parse.urlparse(url)
        host = u.hostname or ""
        if u.scheme not in ("http", "https") or not host or u.username or u.password:
            return "endpoint must be http(s) without credentials"
        try:
            ip = ipaddress.ip_address(host)
        except ValueError:
            return None if host != "metadata.google.internal" else "endpoint not allowed"
        if ip.is_link_local or ip.is_unspecified or ip.is_multicast:
            return "endpoint address not allowed"
        if not allow_private and (ip.is_private or ip.is_loopback):
            return "private endpoints disabled"
    except ValueError:
        return "invalid endpoint"
    return None


def sign_request(key: bytes, body: bytes, ts: Optional[int] = None, nonce: Optional[str] = None) -> Dict[str, str]:
    ts_s = str(ts if ts is not None else int(time.time()))
    nonce = nonce or secrets.token_hex(16)
    mac = hmac.new(key, f"{ts_s}.{nonce}.{sha256_hex(body)}".encode(), hashlib.sha256).hexdigest()
    return {"X-P2P-Gateway": "p2p-gateway", "X-P2P-Timestamp": ts_s, "X-P2P-Nonce": nonce, "X-P2P-Signature": mac}


# ---------------------------------------------------------------- registry & clusters
@dataclass
class Node:
    id: str
    name: str
    kind: str
    vram_gb: float
    ram_gb: float
    cpu_cores: int
    endpoint: str
    models: List[str]
    accepts_gzip: bool
    token_hash: str
    cluster: str = ""
    last_seen: float = field(default_factory=time.monotonic)
    inflight: int = 0
    failures: int = 0
    static: bool = False
    # Set by the gateway (static node = private, enrolled = GATEWAY_NODE_TRUST, or an admin), never by the node.
    # The default is the lowest level, so a node built without one can never serve more than public requests.
    trust: str = "public"
    # model_key(name) -> sha256 hex of the content the node holds. Only the gateway fills it, from the local Ollama's
    # /api/tags (Gateway.refresh_local); HTTP-registered nodes report names only, so theirs stays empty.
    digests: Dict[str, str] = field(default_factory=dict)

    def can_serve(self, model: str, need_gb: float) -> bool:
        if self.models and model not in self.models and f"{model}:latest" not in self.models:
            return False
        cap = self.ram_gb * 0.8 if self.kind == "cpu" else self.vram_gb
        return cap >= need_gb


class Registry:
    def __init__(self, clusters: List[Tuple[str, int]], heartbeat_timeout: float, clock: Clock = time.monotonic):
        self.clusters, self.timeout, self.clock = clusters, heartbeat_timeout, clock
        self.nodes: Dict[str, Node] = {}
        self._lock = threading.Lock()
        # The operator's model allow-list (GATEWAY_MODEL_CATALOG_FILE); None = the catalog rules are off.
        self.model_catalog: Optional[ModelCatalog] = None

    def catalog_reason(self, n: Node, model: str) -> str:
        """Why n may not serve model under the model catalog ("" = it may; always "" without a catalog).

        Security: the digest is the model's identity (CWE-494, CWE-345, ADR-005). A node is used for a catalog model
        only when it proves exactly the pinned digest, so a node serving other weights under the same tag gets no
        work. Distributed workers get no signed execution plan in this gateway, so they cannot prove a digest either.
        """
        cat = self.model_catalog
        if cat is None:
            return ""
        m = cat.lookup(model)
        if m is None:
            return "model not in the gateway catalog"
        d = n.digests.get(model_key(model), "")
        if not d:
            return "node does not report the model's digest"
        if d != m.digest:
            return "node's model digest differs from the catalog"
        return ""

    @property
    def tier_names(self) -> List[str]:
        return [n for n, _ in self.clusters]

    def assign(self, n: Node) -> str:
        if n.kind == "distributed":
            return "distributed"
        if n.kind == "cpu":
            return self.clusters[0][0]
        best = self.clusters[0][0]
        for name, mn in self.clusters:
            if n.vram_gb >= mn:
                best = name
        return best

    def register(self, name: str, kind: str, vram: float, ram: float, cores: int, endpoint: str, models: List[str],
                 gzip_ok: bool, static: bool = False, trust: str = "public") -> Tuple[Node, str]:
        """Add or replace a node by name; return it and its secret token.

        trust comes from the caller (gateway config or the static-node rule), never from the node's request, and a
        re-registration starts again at that level, so an admin promotion never outlives the record.
        """
        token = secrets.token_hex(32)
        n = Node(secrets.token_hex(8), name, kind, vram, ram, cores, endpoint, models, gzip_ok, sha256_hex(token),
                 last_seen=self.clock(), static=static, trust=trust)
        n.cluster = self.assign(n)
        with self._lock:
            for oid in [i for i, o in self.nodes.items() if o.name == name]:
                del self.nodes[oid]  # re-registration replaces
            self.nodes[n.id] = n
        return n, token

    def by_token(self, token: str) -> Optional[Node]:
        h = sha256_hex(token)
        for n in list(self.nodes.values()):
            if hmac.compare_digest(n.token_hash, h):
                return n
        return None

    def heartbeat(self, n: Node, models: Optional[List[str]] = None) -> None:
        n.last_seen = self.clock()
        n.failures = 0
        if models is not None:
            n.models = models

    def online(self, n: Node) -> bool:
        return n.static or (self.clock() - n.last_seen) <= self.timeout

    def rebalance(self) -> List[Dict[str, str]]:
        moved = []
        for n in list(self.nodes.values()):
            c = self.assign(n)
            if c != n.cluster:
                moved.append({"node": n.name, "from": n.cluster, "to": c})
                n.cluster = c
            # drop long-dead dynamic nodes (10x timeout)
            if not n.static and self.clock() - n.last_seen > self.timeout * 10:
                self.nodes.pop(n.id, None)
        return moved

    def candidates(self, model: str, need_gb: float, min_trust: str, cluster: Optional[str] = None) -> List[Node]:
        """Online normal-cluster nodes that can serve the model at or above min_trust, by (tier, inflight).

        Security: min_trust is a required argument so no caller can forget the trust filter (NIST AC-4).
        """
        order = {n: i for i, n in enumerate(self.tier_names)}
        out = [n for n in self.nodes.values() if self.online(n) and n.failures < 3 and n.cluster != "distributed"
               and (cluster is None or n.cluster == cluster) and meets_trust(n.trust, min_trust)
               and n.can_serve(model, need_gb) and not self.catalog_reason(n, model)]  # SECURITY: digest pin
        return sorted(out, key=lambda n: (order.get(n.cluster, 99), n.inflight))

    def distributed(self, model: str, min_trust: str) -> List[Node]:
        """Online distributed-cluster nodes for the model at or above min_trust (same rule as candidates)."""
        out = [n for n in self.nodes.values() if self.online(n) and n.cluster == "distributed" and n.failures < 3
               and meets_trust(n.trust, min_trust) and (not n.models or model in n.models)
               and not self.catalog_reason(n, model)]  # SECURITY: under a catalog, only digest-proving nodes
        return sorted(out, key=lambda n: n.inflight)

    def tiers_status(self) -> List[Dict[str, Any]]:
        res = []
        for i, (name, mn) in enumerate(self.clusters):
            ns = [n for n in self.nodes.values() if n.cluster == name]
            res.append({"name": name, "tier": i, "min_vram_gb": mn, "apex": i == len(self.clusters) - 1,
                        "nodes_total": len(ns), "nodes_online": sum(self.online(n) for n in ns),
                        "total_vram_gb": sum(n.vram_gb for n in ns)})
        return res

    def distributed_status(self) -> Dict[str, Any]:
        ns = [n for n in self.nodes.values() if n.cluster == "distributed"]
        return {"name": "distributed", "nodes_total": len(ns), "nodes_online": sum(self.online(n) for n in ns),
                "total_vram_gb": sum(n.vram_gb for n in ns)}
