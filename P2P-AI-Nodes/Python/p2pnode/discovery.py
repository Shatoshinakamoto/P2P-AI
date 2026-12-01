"""Gateway discovery, suggest mode (NODE-SPEC 3.5, docs/features/node-discovery.md, ADR-021).

Purpose: fetch signed gateway advertisements from the operator's directories, verify them, filter, probe each
gateway's latency (timed by this node) and return a ranked list. It never connects to a gateway for work and
never changes the config: discovery gives no trust (a node attaches to a gateway only because its operator
copied the identity).
Format source of truth: decentralized/protocol (TypeScript), checked by the shared vectors.
Trust boundaries: directory answers and gateway probe answers are untrusted input.
Security controls: Ed25519 verification before time (CWE-347), strict JSON (no duplicate keys, no floats, depth
cap, CWE-694), SSRF defence: https only, no localhost or private or IPv6 literals, and the address is checked
after DNS resolution at connect time (CWE-918), no redirects, size and time caps (CWE-770), TLS verification on
(CWE-295). Dependencies: `cryptography` (already used by the node), standard library.
"""
import base64
import hashlib
import http.client
import ipaddress
import json
import os
import re
import socket
import ssl
import statistics
import time
import urllib.parse

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

ORIGIN_PUBLIC_NETWORK = "public_network"
AD_SIG_PREFIX = b"P2PAD-V1\n"
PROBE_PREFIX = "P2PPROBE-V1\n"
AD_MAX_BYTES = 4096
AD_MAX_LIFETIME = 86400
AD_MAX_SKEW = 120
MAX_DIRS = 8
MAX_ADVERTS = 500
MAX_LIST_BYTES = 2 << 20
PROBE_MAX_BYTES = 2048
SWITCH_MIN_GAIN_MS = 20.0
SWITCH_MIN_GAIN_PCT = 0.25
# Reputation for re-selection (docs/features/node-discovery.md, "Reputation"): the probe outcome of the last HISTORY_ROUNDS discovery rounds per gateway,
# kept in this process only. A node switches only to a gateway that answered every probe in at least the last 2 rounds,
# so one lucky fast answer from a new or flapping gateway does not move it. Bounded (CWE-770).
HISTORY_ROUNDS = 4
HISTORY_MAX_GATEWAYS = 256
_HISTORY = {}

_NODE_ID = re.compile(r"^[A-Za-z0-9._-]{1,64}$")
_HEX64 = re.compile(r"^[0-9a-f]{64}$")
_FIELDS = {"v", "gateway_id", "public_key", "endpoints", "seq", "issued_at", "expires_at", "node_gateway_id", "node_public_key",
           "enrollment", "offers_public", "hub_url", "hub_public_key", "summary", "terms_url", "contact", "reach", "client_access", "offers", "tls_pin_sha256", "role", "open_slots", "sig"}
# ADR-026 (2026-11-16): an endpoint host <gateway_id>.reach.p2p-ai.invalid means "reach this gateway through a relay".
REACH_SUFFIX = ".reach.p2p-ai.invalid"
# ADR-028 client side (2026-11-17): the optional client_access block, the operator's signed statement that people may
# use the gateway as a client (decentralized/protocol/src/advert.ts is the reference).
CLIENT_KEYS = {"mode", "api_url", "signup_url", "features", "terms_url", "logs_prompts", "retention_days"}
CLIENT_MODES = ("key", "signup")
CLIENT_FEATURES = ("chat", "openai_api", "agent_runs")
MAX_RETENTION_DAYS = 3650


class DiscoveryConfigError(ValueError):
    pass


def validate_config(cfg):
    """Raises DiscoveryConfigError for a bad discovery setting. """
    mode = cfg.get("discovery", "off")
    if mode == "off":
        return
    if mode not in ("suggest", "auto"):
        raise DiscoveryConfigError("discovery must be off, suggest or auto")
    dirs = cfg.get("discovery_directories", [])
    if not isinstance(dirs, list) or not 1 <= len(dirs) <= MAX_DIRS:
        raise DiscoveryConfigError("discovery_directories must list 1-%d https URLs" % MAX_DIRS)
    for d in dirs:
        if valid_ad_url(d, False) is None:
            raise DiscoveryConfigError("discovery_directories entries must be public https URLs")
    p = cfg.get("discovery_probes", 5)
    if isinstance(p, bool) or not isinstance(p, int) or not 1 <= p <= 10:
        raise DiscoveryConfigError("discovery_probes must be 1-10")
    for key in ("discovery_denylist", "discovery_allow_regions"):
        v = cfg.get(key, [])
        if not isinstance(v, list) or any(not isinstance(x, str) or not x or len(x) > 64 or re.search(r"[\x00\r\n\t]", x) for x in v):
            raise DiscoveryConfigError("%s entries must be short single-line text" % key)
    if not isinstance(cfg.get("discovery_require_terms", False), bool):
        raise DiscoveryConfigError("discovery_require_terms must be true or false")


# ------------------------------------------------------------------ canonical JSON (matches protocol/src/canonical.ts)

def _canon_string(s):
    out = ['"']
    for ch in s:
        o = ord(ch)
        if ch == '"':
            out.append('\\"')
        elif ch == "\\":
            out.append("\\\\")
        elif ch in "\b\f\n\r\t":
            out.append({"\b": "\\b", "\f": "\\f", "\n": "\\n", "\r": "\\r", "\t": "\\t"}[ch])
        elif o < 0x20:
            out.append("\\u%04x" % o)
        else:
            out.append(ch)
    out.append('"')
    return "".join(out)


def canon_json(v, depth=0):
    """Canonical JSON: keys sorted by UTF-8 bytes, integers only, JavaScript-style string escapes."""
    if depth > 6:
        raise ValueError("too deep")
    if v is None:
        return "null"
    if v is True:
        return "true"
    if v is False:
        return "false"
    if isinstance(v, int):
        return str(v)
    if isinstance(v, str):
        return _canon_string(v)
    if isinstance(v, list):
        return "[" + ",".join(canon_json(e, depth + 1) for e in v) + "]"
    if isinstance(v, dict):
        keys = sorted(v, key=lambda k: k.encode("utf-8"))
        return "{" + ",".join(_canon_string(k) + ":" + canon_json(v[k], depth + 1) for k in keys) + "}"
    raise ValueError("unsupported type")


def _no_float(_):
    raise ValueError("floats are not allowed")


def _pairs(pairs):
    d = {}
    for k, v in pairs:
        if k in d:
            raise ValueError("duplicate key")  # SECURITY: signature confusion (CWE-694)
        d[k] = v
    return d


def _depth_ok(v, depth=0):
    if depth > 6:
        return False
    if isinstance(v, dict):
        return all(_depth_ok(x, depth + 1) for x in v.values())
    if isinstance(v, list):
        return all(_depth_ok(x, depth + 1) for x in v)
    if isinstance(v, int) and not isinstance(v, bool):
        return abs(v) <= 2 ** 53
    return True


def parse_strict(text):
    """json.loads with duplicate keys, floats, huge integers and deep nesting refused. Raises ValueError."""
    v = json.loads(text, object_pairs_hook=_pairs, parse_float=_no_float, parse_constant=_no_float)
    if not _depth_ok(v):
        raise ValueError("too deep or too large")
    return v


# ------------------------------------------------------------------ endpoint rules (matches protocol/src/endpoint.ts)

def private_ip(ip):
    """True for an address a discovery connection must never reach (CWE-918)."""
    if ip.version == 4:
        b = ip.packed
        if (b[0] == 100 and b[1] & 0xC0 == 64) or (b[0] == 192 and b[1] == 0 and b[2] == 0) or (b[0] == 198 and b[1] & 0xFE == 18) or b[0] >= 240:
            return True
    return (ip.is_loopback or ip.is_private or ip.is_link_local or ip.is_multicast or ip.is_unspecified or ip.is_reserved)


def valid_ad_url(raw, allow_private=False):
    """Returns the URL when it is an https URL without user info or fragment and with a public host, else None."""
    if not isinstance(raw, str) or not raw or len(raw) > 256 or re.search(r"[ \t\r\n]", raw):
        return None
    try:
        u = urllib.parse.urlsplit(raw)
        host = u.hostname
        u.port  # noqa: B018 - raises ValueError on a bad port
    except ValueError:
        return None
    if u.scheme != "https" or not u.netloc or u.username is not None or u.password is not None or u.fragment or not host:
        return None
    if allow_private:
        return raw
    h = host.lower()
    if h == "localhost" or h.endswith((".localhost", ".local", ".internal")) or "[" in raw:
        return None
    try:
        ip = ipaddress.ip_address(h)
    except ValueError:
        return None if h.strip("0123456789.") == "" else raw
    return None if ip.version != 4 or private_ip(ip) else raw


# ------------------------------------------------------------------ advertisement

def _b64(s, n):
    try:
        b = base64.b64decode(s, validate=True)
    except Exception:  # noqa: BLE001 - any decode failure is a refusal
        return None
    return b if len(b) == n and base64.b64encode(b).decode() == s else None


def _int(m, k):
    v = m.get(k)
    return v if isinstance(v, int) and not isinstance(v, bool) and v >= 0 else None


def _str(m, k, mx):
    s = m.get(k)
    if not isinstance(s, str) or len(s) > mx or re.search(r"[\x00-\x1f\x7f]", s):
        return None
    return s


class Advert:
    """A verified advertisement. relays and rendezvous are [] unless the record carries reach (ADR-026);
    client_access is None unless the operator lists the gateway for users (ADR-028 client side);
    offers_sandbox is the signed offers.sandbox hint (ADR-037 P3c), False when absent."""
    relays = ()
    rendezvous = ()
    client_access = None
    offers_sandbox = False


def _is_reach_host(raw):
    """True when the URL's host is a relay name of any gateway id."""
    try:
        h = urllib.parse.urlsplit(raw).hostname if isinstance(raw, str) else None
    except ValueError:
        return False
    return bool(h) and h.lower().endswith(REACH_SUFFIX)


def _ad_endpoint(raw, allow_private, gateway_id, has_reach):
    """A normal public https URL, or (only with relays listed) an https URL whose host is this advert's relay name.
    SECURITY: a relay name of another gateway id, or any relay name without relays, is refused (CWE-345, CWE-601)."""
    if not _is_reach_host(raw):
        return valid_ad_url(raw, allow_private)
    if not has_reach or not isinstance(raw, str) or len(raw) > 256 or re.search(r"[ \t\r\n]", raw):
        return None
    try:
        u = urllib.parse.urlsplit(raw)
        u.port  # noqa: B018 - raises ValueError on a bad port
    except ValueError:
        return None
    if u.scheme != "https" or u.username is not None or u.password is not None or u.fragment:
        return None
    return raw if u.hostname == "%s%s" % (gateway_id, REACH_SUFFIX) else None


def _ad_reach(v, allow_private):
    """Parses reach: exactly relays (1-4) and rendezvous (0-4), public https URLs, no duplicates, no relay names.
    Returns (relays, rendezvous) or None."""
    if not isinstance(v, dict) or set(v) != {"relays", "rendezvous"}:
        return None
    out = []
    for k, lo in (("relays", 1), ("rendezvous", 0)):
        arr = v[k]
        if not isinstance(arr, list) or not lo <= len(arr) <= 4 or len(set(map(str, arr))) != len(arr):
            return None
        for e in arr:
            if not isinstance(e, str) or _is_reach_host(e) or valid_ad_url(e, allow_private) is None:
                return None
        out.append(list(arr))
    return out[0], out[1]


def _ad_client(v, allow_private):
    """Parses client_access: exactly CLIENT_KEYS, a known mode, public https URLs (no relay names), 1-3 distinct known
    features, a boolean logs_prompts and retention_days 0-3650 (0 when prompts are not logged). Returns a dict or None.
    SECURITY: no private targets or relay names (CWE-918); the record cannot promise what the fields cannot say (CWE-451)."""
    if not isinstance(v, dict) or set(v) != CLIENT_KEYS:
        return None

    def url(u):
        return isinstance(u, str) and u != "" and len(u) <= 256 and not _is_reach_host(u) and \
            valid_ad_url(u, allow_private) is not None

    mode = v["mode"]
    if mode not in CLIENT_MODES or not url(v["api_url"]):
        return None
    if (v["signup_url"] != "") if mode == "key" else not url(v["signup_url"]):
        return None
    f = v["features"]
    if not isinstance(f, list) or not 1 <= len(f) <= len(CLIENT_FEATURES) or any(x not in CLIENT_FEATURES for x in f) \
            or len(set(f)) != len(f):
        return None
    if v["terms_url"] != "" and not url(v["terms_url"]):
        return None
    logs, days = v["logs_prompts"], v["retention_days"]
    if not isinstance(logs, bool) or isinstance(days, bool) or not isinstance(days, int) or not 0 <= days <= MAX_RETENTION_DAYS:
        return None
    if not logs and days != 0:
        return None
    return dict(v, features=list(f))


def verify_advert(text, now, allow_private=False):
    """Verifies one advertisement text in the protocol's fixed order. Returns (Advert, "") or (None, error code).
    SECURITY: fails closed on every irregularity; the signature is checked before the time."""
    if len(text.encode("utf-8")) > AD_MAX_BYTES:
        return None, "too_large"
    try:
        m = parse_strict(text)
    except (ValueError, RecursionError):
        return None, "bad_json"
    if not isinstance(m, dict):
        return None, "bad_json"
    if any(k not in _FIELDS for k in m):
        return None, "bad_shape"
    bad = (None, "bad_shape")
    if m.get("v") != 1 or isinstance(m.get("v"), bool):
        return bad
    ep, sm = m.get("endpoints"), m.get("summary")
    if not isinstance(ep, dict) or not isinstance(sm, dict) or len(ep) != 3:
        return bad
    a = Advert()
    has_reach = "reach" in m
    if has_reach:
        r = _ad_reach(m["reach"], allow_private)
        if r is None:
            return bad
        a.relays, a.rendezvous = r
    if "client_access" in m:
        a.client_access = _ad_client(m["client_access"], allow_private)
        if a.client_access is None:
            return bad
    if "offers" in m:
        # SECURITY: exactly {"sandbox": bool} (decentralized/protocol/src/advert.ts checkOffers, CWE-20); a hint only.
        o = m["offers"]
        if not isinstance(o, dict) or not ({"sandbox"} <= set(o) <= {"sandbox", "sandbox_os"}) or not isinstance(o["sandbox"], bool):
            return bad
        if "sandbox_os" in o:
            # ADR-039 M0: 1-4 distinct of a closed set, only with sandbox true (CWE-20).
            so = o["sandbox_os"]
            if (not o["sandbox"] or not isinstance(so, list) or not 1 <= len(so) <= 4 or len(set(map(str, so))) != len(so)
                    or not all(isinstance(e, str) and e in ("linux", "windows", "mac", "universal") for e in so)):
                return bad
        a.offers_sandbox = o["sandbox"]
    # ADR-039 M0 (minimal compat, ADR-034 deprecated node): role "gateway" is accepted; a dev-orchestrator record and any
    # open_slots are refused, so this node never joins one (it would need the owner opt-in the Go node adds later).
    if "open_slots" in m or ("role" in m and m["role"] != "gateway"):
        return bad
    if "tls_pin_sha256" in m:
        # SECURITY: exactly 64 lowercase hex (ADR-037 P4, advert.ts, CWE-20). Accepted so pinned adverts still parse;
        # this deprecated node does not pin with it (ADR-034).
        pin = m["tls_pin_sha256"]
        if not isinstance(pin, str) or re.fullmatch(r"[0-9a-f]{64}", pin) is None:
            return bad
    claimed_id = m.get("gateway_id")  # checked against the key below; a mismatch fails closed there
    urls = {}
    for k in ("api", "attach", "probe"):
        u = _ad_endpoint(ep.get(k), allow_private, claimed_id, has_reach)
        if u is None:
            return None, "bad_endpoint"
        urls[k] = u
    a.api, a.attach, a.probe = urls["api"], urls["attach"], urls["probe"]
    a.seq, a.issued_at, a.expires_at = _int(m, "seq"), _int(m, "issued_at"), _int(m, "expires_at")
    if None in (a.seq, a.issued_at, a.expires_at):
        return bad
    if a.expires_at <= a.issued_at or a.expires_at - a.issued_at > AD_MAX_LIFETIME:
        return None, "bad_time"
    a.enrollment = _str(m, "enrollment", 16)
    if a.enrollment not in ("closed", "approval", "open"):
        return None, "bad_enrollment"
    a.node_gateway_id, a.node_public_key = _str(m, "node_gateway_id", 64), _str(m, "node_public_key", 64)
    if a.node_gateway_id is None or not _NODE_ID.match(a.node_gateway_id) or a.node_public_key is None or not _HEX64.match(a.node_public_key):
        return bad
    if not isinstance(m.get("offers_public"), bool):
        return bad
    a.hub_url, a.hub_public_key = _str(m, "hub_url", 256), _str(m, "hub_public_key", 64)
    if a.hub_url is None or a.hub_public_key is None or (a.hub_url == "") != (a.hub_public_key == ""):
        return bad
    if a.hub_url and (valid_ad_url(a.hub_url, allow_private) is None or _is_reach_host(a.hub_url) or not _HEX64.match(a.hub_public_key)):
        return bad
    models = sm.get("models")
    if not isinstance(models, list) or len(models) > 64 or any(not isinstance(x, str) or len(x) > 128 for x in models):
        return bad
    a.models = list(models)
    nodes = sm.get("nodes")
    if not isinstance(nodes, dict) or any(_int(nodes, k) is None for k in ("private", "trusted", "public")):
        return bad
    a.nodes = {k: nodes[k] for k in ("private", "trusted", "public")}
    a.region = _str(sm, "region", 32)
    a.terms_url = _str(m, "terms_url", 256)
    a.contact = _str(m, "contact", 128)
    if a.region is None or a.terms_url is None or a.contact is None:
        return bad
    if a.terms_url and (valid_ad_url(a.terms_url, allow_private) is None or _is_reach_host(a.terms_url)):
        return bad
    a.public_key = m.get("public_key")
    pk = _b64(a.public_key, 32) if isinstance(a.public_key, str) else None
    if pk is None:
        return None, "bad_key"
    a.gateway_id = m.get("gateway_id")
    if a.gateway_id != hashlib.sha256(pk).hexdigest()[:40]:
        return None, "bad_id"
    sig = _b64(m.get("sig"), 64) if isinstance(m.get("sig"), str) else None
    body = dict(m)
    body.pop("sig", None)
    try:
        a.key = Ed25519PublicKey.from_public_bytes(pk)
        if sig is None:
            return None, "bad_signature"
        a.key.verify(sig, AD_SIG_PREFIX + canon_json(body).encode("utf-8"))
    except (InvalidSignature, ValueError):
        return None, "bad_signature"
    if now + AD_MAX_SKEW < a.issued_at:
        return None, "bad_time"
    if now >= a.expires_at:
        return None, "expired"
    return a, ""


def verify_probe_reply(body, nonce, a, now):
    """True only for a reply that echoes the nonce, names the gateway and verifies under the advertised key."""
    try:
        m = parse_strict(body.decode("utf-8"))
    except (ValueError, UnicodeDecodeError, RecursionError):
        return False
    if not isinstance(m, dict):
        return False
    ts = m.get("ts")
    if m.get("nonce") != nonce or m.get("gateway_id") != a.gateway_id or not isinstance(ts, int) or isinstance(ts, bool) or abs(ts - now) > AD_MAX_SKEW:
        return False
    sig = _b64(m.get("sig"), 64) if isinstance(m.get("sig"), str) else None
    if sig is None:
        return False
    try:
        a.key.verify(sig, ("%s%s\n%d\n%s" % (PROBE_PREFIX, nonce, ts, a.gateway_id)).encode())
    except InvalidSignature:
        return False
    return True


# ------------------------------------------------------------------ network

class _CheckedHTTPS(http.client.HTTPSConnection):
    """HTTPS connection that resolves the name itself and refuses a private or metadata address at connect
    time (DNS rebinding, CWE-918). TLS verification stays on (CWE-295)."""

    def __init__(self, host, allow_private, ctx, timeout):
        super().__init__(host, timeout=timeout, context=ctx)
        self._allow_private = allow_private

    def connect(self):
        last = OSError("no address")
        for fam, typ, proto, _, sa in socket.getaddrinfo(self.host, self.port or 443, 0, socket.SOCK_STREAM):
            ip = ipaddress.ip_address(sa[0])
            if not self._allow_private and (private_ip(ip) or ip.version != 4):
                last = OSError("address not allowed")
                continue
            try:
                s = socket.socket(fam, typ, proto)
                s.settimeout(self.timeout)
                s.connect(sa)
            except OSError as e:
                last = e
                continue
            self.sock = self._context.wrap_socket(s, server_hostname=self.host)
            return
        raise last


def get_limited(url, mx, allow_private=False, ctx=None, timeout=10.0):
    """GET url and return at most mx bytes. Raises OSError/ValueError on any problem; never follows redirects."""
    u = urllib.parse.urlsplit(url)
    ctx = ctx or ssl.create_default_context()
    c = _CheckedHTTPS(u.hostname, allow_private, ctx, timeout)
    if u.port:
        c.port = u.port
    try:
        path = u.path or "/"
        c.request("GET", path + ("?" + u.query if u.query else ""), headers={"User-Agent": "p2pnode-discovery/1", "Accept": "application/json"})
        r = c.getresponse()
        if r.status != 200:
            raise ValueError("status %d" % r.status)
        b = r.read(mx + 1)
        if len(b) > mx:
            raise ValueError("answer too large")
        return b
    finally:
        c.close()


def probe_median(a, n, now, allow_private=False, ctx=None):
    """n probes with fresh nonces, each round trip timed here; returns the median in ms or None (one bad answer fails)."""
    rtts = []
    for _ in range(n):
        nonce = os.urandom(16).hex()
        t0 = time.perf_counter()
        try:
            body = get_limited(a.probe + "?nonce=" + nonce, PROBE_MAX_BYTES, allow_private, ctx)
        except (OSError, ValueError):
            return None
        rtt = (time.perf_counter() - t0) * 1000
        if not verify_probe_reply(body.strip(), nonce, a, int(now())):
            return None
        rtts.append(rtt)
    return statistics.median_high(rtts)


def _fetch_best(directories, now, allow_private, ctx, rejected):
    """Fetches every directory's list and keeps, per gateway id, the verified record with the highest seq.
    SECURITY: each list is size-capped (CWE-400) and every record is verified before use (CWE-345, CWE-347);
    reasons never contain record text (CWE-117)."""
    best = {}
    for d in directories:
        try:
            body = get_limited(d.rstrip("/") + "/v1/adverts", MAX_LIST_BYTES, allow_private, ctx)
            lst = json.loads(body.decode("utf-8")).get("adverts")
        except (OSError, ValueError, AttributeError):
            rejected[d] = "directory unreachable or bad answer"
            continue
        if not isinstance(lst, list) or len(lst) > MAX_ADVERTS:
            rejected[d] = "bad directory answer"
            continue
        for text in lst:
            a, code = verify_advert(text, int(now()), allow_private) if isinstance(text, str) else (None, "bad_shape")
            if a is None:
                rejected["advert from " + d] = code
                continue
            cur = best.get(a.gateway_id)
            if cur is None or a.seq > cur.seq:
                best[a.gateway_id] = a
    return best


def discover(cfg, now=time.time, allow_private=False, ctx=None):
    """Fetches, verifies, filters and probes; returns (ranked entries best first, rejected reasons).
    Never connects to a gateway for work. Reasons never contain record text."""
    rejected = {}
    if cfg.get("discovery", "off") not in ("suggest", "auto"):
        return [], {"discovery": "off"}
    best = _fetch_best(cfg["discovery_directories"], now, allow_private, ctx, rejected)
    out = []
    for gid, a in best.items():
        if gid in cfg.get("discovery_denylist", []):
            rejected[gid] = "denylisted"
        elif a.enrollment == "closed":
            rejected[gid] = "enrollment closed (no token)"
        elif cfg.get("discovery_allow_regions") and a.region not in cfg["discovery_allow_regions"]:
            rejected[gid] = "region not allowed"
        elif cfg.get("discovery_require_terms") and not a.terms_url:
            rejected[gid] = "no terms published"
        else:
            ms = probe_median(a, cfg.get("discovery_probes", 5), now, allow_private, ctx)
            if ms is None:
                rejected[gid] = "probe failed"
                continue
            out.append({"gateway_id": gid, "api": a.api, "attach": a.attach, "enrollment": a.enrollment, "region": a.region,
                        "terms_url": a.terms_url, "models": a.models, "median_ms": ms, "public_key": a.public_key,
                        "node_gateway_id": a.node_gateway_id, "node_public_key": a.node_public_key,
                        # ADR-026: the advert's relays (1-4 https URLs) when attach is a relay name, else [].
                        "relays": list(a.relays)})
    out.sort(key=lambda e: (e["median_ms"], e["gateway_id"]))
    return out, rejected


def discover_clients(directories, probes=3, now=time.time, allow_private=False, ctx=None):
    """ADR-028 client side: gateways whose operator lists them for users (a client_access block), fastest first.

    For client apps such as TandemForge, not for nodes: enrollment does not matter here. Each entry has gateway_id,
    public_key, region, models, nodes (counts per trust level), terms_url, contact, median_ms and client_access (a copy of the verified block).
    Returns (entries, rejected reasons). Never sends a prompt or a key anywhere.

    SECURITY: the same verification as discover (signature, id from key, closed client_access rules; CWE-345,
    CWE-451); directories must be public https (CWE-918); latency is measured here with fresh-nonce probes, so a
    directory cannot reorder the list (NIST SC-7); at most 4 directories and 1-5 probes (CWE-400)."""
    rejected = {}
    if not isinstance(directories, list) or not 1 <= len(directories) <= 4 or \
            any(not isinstance(u, str) or valid_ad_url(u, allow_private) is None for u in directories):
        raise DiscoveryConfigError("directories must be 1-4 public https URLs")
    if isinstance(probes, bool) or not isinstance(probes, int) or not 1 <= probes <= 5:
        raise DiscoveryConfigError("probes must be 1-5")
    best = _fetch_best(directories, now, allow_private, ctx, rejected)
    out = []
    for gid, a in best.items():
        if a.client_access is None:
            continue  # not listed for users; not a rejection
        ms = probe_median(a, probes, now, allow_private, ctx)
        if ms is None:
            rejected[gid] = "probe failed"
            continue
        ca = dict(a.client_access)
        ca["features"] = list(ca["features"])
        out.append({"gateway_id": gid, "public_key": a.public_key, "region": a.region, "models": list(a.models),
                    "nodes": dict(a.nodes), "terms_url": a.terms_url, "contact": a.contact, "median_ms": ms,
                    "client_access": ca})
    out.sort(key=lambda e: (e["median_ms"], e["gateway_id"]))
    return out, rejected


def select_gateway(current_id, ranked):
    """The gateway to use from a ranked list (best first): keep the current one unless it is gone or the best one
    is at least 20 ms and 25 % faster (hysteresis, no flapping). Pure and deterministic. Returns an entry or None."""
    if not ranked:
        return None
    best = ranked[0]
    for e in ranked:
        if e["gateway_id"] != current_id:
            continue
        gain = e["median_ms"] - best["median_ms"]
        if best["gateway_id"] != current_id and gain >= SWITCH_MIN_GAIN_MS and gain >= e["median_ms"] * SWITCH_MIN_GAIN_PCT:
            return best
        return e
    return best


def record_round(history, open_list, rejected):
    """Appends this round's outcome per gateway: "1" for a verified, probed open gateway, "0" for a probe failure. Keeps
    the last HISTORY_ROUNDS outcomes and at most HISTORY_MAX_GATEWAYS gateways (the oldest entry goes first). Gateways
    not seen this round are left as they are."""
    for gid, ok in [(e["gateway_id"], "1") for e in open_list] + [(g, "0") for g, why in rejected.items() if why == "probe failed"]:
        h = history.pop(gid, "")
        history[gid] = (h + ok)[-HISTORY_ROUNDS:]
    while len(history) > HISTORY_MAX_GATEWAYS:
        history.pop(next(iter(history)))


def proven(history, gid):
    """True when the gateway answered in at least the last 2 recorded rounds and failed none of the last HISTORY_ROUNDS."""
    h = history.get(gid, "")
    return len(h) >= 2 and "0" not in h


def switch_candidates(current_id, open_list, history):
    """The open gateways re-selection may choose from, best first. With the current gateway still listed: it plus the
    proven others. Without it (first start or it left the list): the proven ones, or every open one when none is proven
    yet (a node must join somewhere). Pure.
    SECURITY: reputation is what this node measured itself, never what a gateway claims (CWE-345)."""
    if any(e["gateway_id"] == current_id for e in open_list):
        return [e for e in open_list if e["gateway_id"] == current_id or proven(history, e["gateway_id"])]
    ok = [e for e in open_list if proven(history, e["gateway_id"])]
    return ok or list(open_list)


class AutoError(Exception):
    pass


def reselect_auto(cfg, current_id="", now=time.time, allow_private=False, ctx=None, history=None):
    """resolve_auto for a node that already joined the gateway with advert id current_id ("" = none yet). Returns
    (cfg, entry, changed). changed is True only when the best open gateway beats the current one by the hysteresis rule (at
    least 20 ms and 25 % faster) or the current one left the verified open list; otherwise the entry is the current gateway
    and cfg is returned unchanged, so a node does not flap. Only a gateway that answered in at least the last 2 rounds
    and failed none of the last 4 can be switched to (see switch_candidates); history defaults to this process's store. Raises AutoError when discovery finds nothing (a directory is
    down): the caller keeps its gateway. Same SECURITY properties as resolve_auto."""
    if cfg.get("discovery") != "auto":
        raise AutoError("discovery is not auto")
    ranked, rejected = discover(cfg, now, allow_private, ctx)
    open_list = [e for e in ranked if e["enrollment"] == "open"]
    history = _HISTORY if history is None else history
    record_round(history, open_list, rejected)
    pick = select_gateway(current_id, switch_candidates(current_id, open_list, history))
    if pick is None:
        raise AutoError("no open gateway found")
    if current_id and pick["gateway_id"] == current_id:
        return cfg, pick, False
    gid, key = pick.get("node_gateway_id"), pick.get("node_public_key")
    if not isinstance(gid, str) or not re.fullmatch(r"[A-Za-z0-9._-]{1,64}", gid) or not isinstance(key, str) or not re.fullmatch(r"[0-9a-f]{64}", key):
        raise AutoError("advertised gateway identity is malformed")
    out = dict(cfg)
    out["gateway_url"] = pick["attach"].rstrip("/")
    out["gateway_id"] = gid
    out["gateway_public_key_hex"] = key
    return out, pick, True


def resolve_auto(cfg, now=time.time, allow_private=False, ctx=None):
    """Turns discovery="auto" into a connectable config: keeps only verified gateways whose enrollment is "open" (the only
    mode that takes a node without a token), picks the lowest measured latency and fills gateway_url, gateway_id and
    gateway_public_key_hex from that advert. Returns (new cfg, chosen entry). The node never gets a token for a discovered
    gateway, so it joins at the public trust level only.
    SECURITY: only entries that passed every advert and probe check qualify (CWE-345); the attach URL is https by the advert
    rules (CWE-319); nothing is chosen when no gateway qualifies (fail closed)."""
    out, pick, _ = reselect_auto(cfg, "", now, allow_private, ctx)
    return out, pick
