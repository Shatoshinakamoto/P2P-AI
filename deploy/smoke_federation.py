"""Federation smoke test (TEST ONLY) for deploy/compose.yml + deploy/compose.federation.yml, stdlib only.

Where it fits: platform roadmap phase 7c. scripts/p2p.py docker-federation (docs/commands/
p2p-docker-federation.md) starts a federation hub and two member gateways and runs this script once per
phase (SMOKE_PHASE), changing the stack in between:

  setup    (fed-setup service, before the members start) the hub answers over verified HTTPS only; plain
           HTTP gets no hub answer; admin routes need the admin key; the member listener's identity
           matches the admin view; two member tokens are issued and written owner-only, one into each
           member's volume. Prints FED_HUB_KEY=<64 hex> for the runner.
  pending  both members are connected and pending: the hub routes nothing to them (503). The admin then
           approves both at level trusted.
  routed   member A (nodes trusted) has one trusted entry, member B (nodes public) one public entry even
           though it was approved as trusted (effective trust). Model A is served by member A's Ollama
           with X-P2P-Trust: trusted, also streamed; model B by member B's Ollama; model B at level
           trusted is refused (503) and never reaches B; a request with tools never reaches a member;
           both members count the completed requests.
  revoke   the admin revokes member B: B's entries leave routing, model B gets 503, model A still works,
           B's link leaves the connected state and the hub lists B as revoked.
  restart  (after the runner restarted the hub) member A reconnects with its approval kept (members file),
           serves model A again; B stays revoked and gets no work.
Each phase that sends requests creates one hub user key and revokes it in a finally block.

Env: SMOKE_PHASE; SMOKE_HUB and SMOKE_HUB_MEMBER (https URLs), SMOKE_CA_FILE, FED_HUB_ADMIN_KEY;
setup only: SMOKE_TOKEN_A_DIR, SMOKE_TOKEN_B_DIR; other phases: SMOKE_MEMBER_A, SMOKE_MEMBER_B (http URLs
on the private network), GATEWAY_ADMIN_KEY and FED_B_ADMIN_KEY (the members' admin keys), SMOKE_MODEL,
SMOKE_MODEL_B, SMOKE_MOCK_A_URL, SMOKE_MOCK_B_URL.

Security:
  - TLS to the hub is always verified against the run's CA (ssl.create_default_context with cafile,
    hostname checked, TLS 1.2 minimum); verification is never turned off (CWE-295, NIST SC-8).
  - Every input is validated before use: the phase against an allow-list, URLs as http(s) with a host and
    no userinfo, query or fragment, directories as absolute paths, model names against the runtime's name
    alphabet (CWE-20, CWE-22).
  - Secrets (admin keys, member tokens, user keys) are sent only as bearer headers or written to
    owner-only files created with O_EXCL; nothing secret is printed (CWE-532, CWE-732). The only value
    printed for the runner is the hub's public key, after a 64-hex check.
  - The checks assert fail-closed behaviour: unapproved and revoked members get no work, a request never
    reaches a member below its trust level, and non-plain requests never leave the hub (NIST AC-3, AC-4,
    SC-7, SI-10 as a test).
"""
import http.client
import json
import os
import re
import ssl
import sys
import time
import urllib.parse

PHASES = ("setup", "pending", "routed", "revoke", "restart")
MODEL_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}")
HEX64_RE = re.compile(r"[0-9a-f]{64}")
HEX40_RE = re.compile(r"[0-9a-f]{40}")
TOKEN_RE = re.compile(r"p2pfed_[0-9a-f]{64}")
HUB_ID = "fed-hub-1"
REQUESTS = 3
WAIT_S = 90
# The gateway allows 5 requests a second per key (burst 10); stay below it.
PACE_S = 0.25
_last = [0.0]
results = []


def fail_input(msg):
    """Exit 2 for a bad setting without echoing its value (CWE-117, CWE-532)."""
    print(msg, file=sys.stderr)
    sys.exit(2)


def url_env(name, schemes):
    """The env URL `name` without a trailing '/', if its scheme is allowed and it has only a host[:port]."""
    v = os.environ.get(name, "").strip()
    u = urllib.parse.urlsplit(v)
    # SECURITY: allow-listed scheme; no userinfo, path, query or fragment (CWE-20).
    if u.scheme not in schemes or not u.hostname or u.username or u.query or u.fragment or u.path not in ("", "/"):
        fail_input(f"{name} must be a {'/'.join(schemes)} URL with a host only")
    return v.rstrip("/")


def secret_env(name):
    v = os.environ.get(name, "")
    if len(v) < 16:
        fail_input(f"{name} is missing or shorter than 16 characters")
    return v


PHASE = os.environ.get("SMOKE_PHASE", "").strip()
if PHASE not in PHASES:
    fail_input("SMOKE_PHASE must be one of: " + ", ".join(PHASES))
HUB = url_env("SMOKE_HUB", ("https",))
HUB_MEMBER = url_env("SMOKE_HUB_MEMBER", ("https",))
HUB_ADMIN = secret_env("FED_HUB_ADMIN_KEY")
CA_FILE = os.environ.get("SMOKE_CA_FILE", "").strip()
if not os.path.isabs(CA_FILE) or not os.path.isfile(CA_FILE):
    fail_input("SMOKE_CA_FILE must be an absolute path to the run's CA certificate")
# SECURITY: verified TLS with the run's CA only; hostname checking stays on (CWE-295, CWE-297).
TLS = ssl.create_default_context(cafile=CA_FILE)
TLS.minimum_version = ssl.TLSVersion.TLSv1_2

if PHASE != "setup":
    MEMBER_A = url_env("SMOKE_MEMBER_A", ("http", "https"))
    MEMBER_B = url_env("SMOKE_MEMBER_B", ("http", "https"))
    ADMIN_A = secret_env("GATEWAY_ADMIN_KEY")
    ADMIN_B = secret_env("FED_B_ADMIN_KEY")
    MODEL_A = os.environ.get("SMOKE_MODEL", "")
    MODEL_B = os.environ.get("SMOKE_MODEL_B", "")
    if not MODEL_RE.fullmatch(MODEL_A) or not MODEL_RE.fullmatch(MODEL_B) or MODEL_A == MODEL_B:
        fail_input("SMOKE_MODEL and SMOKE_MODEL_B must be two different model names")
    MOCK_A = url_env("SMOKE_MOCK_A_URL", ("http",))
    MOCK_B = url_env("SMOKE_MOCK_B_URL", ("http",))


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + ((" :: " + str(detail)[:200]) if not ok and detail else ""), flush=True)


def pace():
    wait = _last[0] + PACE_S - time.monotonic()
    if wait > 0:
        time.sleep(wait)
    _last[0] = time.monotonic()


def request(base, method, path, key=None, body=None, headers=None, timeout=60, raw_out=False):
    """One HTTP(S) request; return (status, body bytes). Status 0 means no HTTP answer (connection error).

    Security: HTTPS uses the verified TLS context above; the bearer key goes only in the header; the
    body read is bounded to 8 MiB (CWE-400).
    """
    u = urllib.parse.urlsplit(base)
    port = u.port or (443 if u.scheme == "https" else 80)
    if u.scheme == "https":
        conn = http.client.HTTPSConnection(u.hostname, port, timeout=timeout, context=TLS)
    else:
        conn = http.client.HTTPConnection(u.hostname, port, timeout=timeout)
    h = {"Content-Type": "application/json"}
    if key:
        h["Authorization"] = "Bearer " + key
    h.update(headers or {})
    try:
        conn.request(method, path, body=None if body is None else json.dumps(body).encode(), headers=h)
        r = conn.getresponse()
        data = r.read(8 << 20)
        return r.status, data
    except (OSError, http.client.HTTPException, ssl.SSLError):
        return 0, b""
    finally:
        conn.close()


def js(raw):
    try:
        v = json.loads(raw)
        return v if isinstance(v, dict) else {}
    except ValueError:
        return {}


def hub(method, path, key=None, body=None, headers=None):
    return request(HUB, method, path, key, body, headers)


def wait_for(fn, seconds=WAIT_S):
    """Call fn() once a second until it returns a true value or `seconds` pass; return the last value."""
    v = None
    for _ in range(seconds):
        v = fn()
        if v:
            return v
        time.sleep(1)
    return v


def write_token(directory, token):
    """Write token to <directory>/token, owner-only, refusing an existing file or a symlink.

    Security: O_EXCL|O_NOFOLLOW with mode 0600 in one step (CWE-732, CWE-59, CWE-367); the directory must
    be absolute (CWE-22).
    """
    if not os.path.isabs(directory) or ".." in directory.split(os.sep) or not os.path.isdir(directory):
        fail_input("token directories must be absolute existing directories")
    path = os.path.join(directory, "token")
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0), 0o600)
    with os.fdopen(fd, "w", encoding="ascii") as f:
        f.write(token + "\n")
    return oct(os.stat(path).st_mode & 0o777)


# ---- setup --------------------------------------------------------------------------------------------

def phase_setup():
    st = wait_for(lambda: (lambda s: s if s[0] == 200 else None)(hub("GET", "/v1/admin/federation/hub", HUB_ADMIN)), 60)
    s, raw = st or (0, b"")
    doc = js(raw)
    key = str(doc.get("hub_public_key_hex", ""))
    check("hub admin answers over HTTPS verified with the run's CA", s == 200 and doc.get("enabled") is True, s)
    check("hub id and a 64-hex command key", doc.get("hub_id") == HUB_ID and HEX64_RE.fullmatch(key) is not None,
          doc.get("hub_id"))
    check("no members and no tokens yet", (doc.get("members") or {}) == {"pending": 0, "approved": 0, "revoked": 0}
          and doc.get("tokens") == 0, doc.get("members"))
    s, _ = hub("GET", "/v1/admin/federation/hub")
    check("hub admin route without a key is 401", s == 401, s)
    s, _ = hub("GET", "/v1/admin/federation/members", "wrong-key-0123456789")
    check("hub admin route with a wrong key is 401", s == 401, s)
    for name, base in (("API", HUB), ("member listener", HUB_MEMBER)):
        u = urllib.parse.urlsplit(base)
        s, raw = request("http://" + u.netloc, "GET", "/v1/member/identity")
        # Go's TLS server answers plain HTTP with a bare 400 and no content; never a hub document.
        check(f"plain HTTP to the hub {name} gets no hub answer", s != 200 and b"hub_id" not in raw, s)
    s, raw = request(HUB_MEMBER, "GET", "/v1/member/identity")
    ident = js(raw)
    check("member listener identity matches the admin view (hub id and key)",
          s == 200 and ident.get("hub_id") == HUB_ID and ident.get("hub_public_key_hex") == key, (s, ident))
    s, raw = request(HUB_MEMBER, "POST", "/v1/member/hello", "p2pfed_" + "0" * 64, {})
    check("member hello with an unknown token is refused (401)", s == 401, s)

    tokens = {}
    for label in ("member-a", "member-b"):
        s, raw = hub("POST", "/v1/admin/federation/tokens", HUB_ADMIN, {"label": label})
        t = js(raw)
        tokens[label] = (str(t.get("token", "")), str(t.get("token_id", "")))
        check(f"token for {label} issued once (201, p2pfed_ format)",
              s == 201 and TOKEN_RE.fullmatch(tokens[label][0]) is not None and tokens[label][1], s)
    s, raw = hub("GET", "/v1/admin/federation/tokens", HUB_ADMIN)
    listed = js(raw).get("tokens") or []
    check("token listing shows both, never the token itself",
          s == 200 and len(listed) == 2 and all(t[0] not in raw.decode("utf-8", "replace") for t in tokens.values()),
          len(listed))
    if not all(TOKEN_RE.fullmatch(t[0]) for t in tokens.values()):
        return
    mode_a = write_token(os.environ.get("SMOKE_TOKEN_A_DIR", ""), tokens["member-a"][0])
    mode_b = write_token(os.environ.get("SMOKE_TOKEN_B_DIR", ""), tokens["member-b"][0])
    check("member tokens written owner-only (0600), one per member volume", mode_a == mode_b == "0o600", (mode_a, mode_b))
    if HEX64_RE.fullmatch(key):
        # SECURITY: public information, checked as 64 hex before it is printed (CWE-117).
        print("FED_HUB_KEY=" + key, flush=True)


# ---- helpers for the routed phases --------------------------------------------------------------------

def member_status(base, key):
    s, raw = request(base, "GET", "/v1/admin/federation", key)
    return js(raw) if s == 200 else {}


def member_ids():
    """Wait until both members report a member id; return (id A, id B, status A, status B)."""
    def both():
        a, b = member_status(MEMBER_A, ADMIN_A), member_status(MEMBER_B, ADMIN_B)
        ok = HEX40_RE.fullmatch(str(a.get("member_id", ""))) and HEX40_RE.fullmatch(str(b.get("member_id", "")))
        return (a, b) if ok else None
    got = wait_for(both)
    a, b = got or ({}, {})
    return str(a.get("member_id", "")), str(b.get("member_id", "")), a, b


def hub_members():
    s, raw = hub("GET", "/v1/admin/federation/members", HUB_ADMIN)
    return {str(m.get("member_id")): m for m in (js(raw).get("members") or [])} if s == 200 else {}


def hub_online_entries():
    """Names of the hub's online registry entries (GET /v1/status, admin)."""
    s, raw = hub("GET", "/v1/status", HUB_ADMIN)
    return sorted(str(n.get("name")) for n in (js(raw).get("nodes") or []) if n.get("online")) if s == 200 else []


def entry(mid, level):
    return "fed-" + mid[:12] + "-" + level


def generations(base):
    s, raw = request(base, "GET", "/mock/stats", timeout=10)
    g = js(raw).get("generations") if s == 200 else None
    return g if isinstance(g, dict) else {}


def chat(key, model, trust=None, extra=None, stream=False):
    pace()
    body = {"model": model, "messages": [{"role": "user", "content": "hi"}], "stream": stream}
    body.update(extra or {})
    s, raw = hub("POST", "/v1/chat/completions", key, body, {"X-P2P-Trust": trust} if trust else None)
    if stream:
        return s, raw.decode("utf-8", "replace")
    txt = ((js(raw).get("choices") or [{}])[0].get("message") or {}).get("content", "")
    return s, txt


def burst(key, model, trust=None, n=REQUESTS):
    """n chat requests; return (statuses and texts, delta of member A's mock, delta of member B's mock)."""
    ga, gb = generations(MOCK_A), generations(MOCK_B)
    out = [chat(key, model, trust) for _ in range(n)]
    ga2, gb2 = generations(MOCK_A), generations(MOCK_B)
    return out, int(ga2.get(model, 0)) - int(ga.get(model, 0)), int(gb2.get(model, 0)) - int(gb.get(model, 0))


def with_user_key(fn):
    s, raw = hub("POST", "/v1/admin/keys", HUB_ADMIN, {"name": "smoke-fed-" + PHASE, "monthly_token_cap": 100000})
    k = js(raw)
    uk, kid = str(k.get("key") or ""), str(k.get("id") or "")
    check("hub admin creates a user key", s in (200, 201) and uk and kid, s)
    if not uk:
        return
    try:
        fn(uk)
    finally:
        s, _ = hub("DELETE", "/v1/admin/keys/" + urllib.parse.quote(kid, safe=""), HUB_ADMIN)
        check("user key revoked", s in (200, 204), s)


def completed(base, key):
    return int(((member_status(base, key).get("counts") or {}).get("completed")) or 0)


# ---- phases --------------------------------------------------------------------------------------------

def phase_pending():
    a_id, b_id, a, b = member_ids()
    check("both members have a 40-hex member id, and they differ", a_id and b_id and a_id != b_id, (a_id, b_id))
    got = wait_for(lambda: (lambda m: m if a_id in m and b_id in m and m[a_id].get("connected")
                            and m[b_id].get("connected") else None)(hub_members()))
    m = got or {}
    check("the hub lists both members as connected and pending",
          bool(m) and m[a_id].get("status") == "pending" and m[b_id].get("status") == "pending", m)
    check("each member joined with its own token",
          bool(m) and m[a_id].get("token_id") and m[a_id].get("token_id") != m[b_id].get("token_id"))
    check("pending members have no routing entries",
          bool(m) and not m[a_id].get("entries") and not m[b_id].get("entries") and not hub_online_entries(),
          hub_online_entries())
    check("member A and B report state connected",
          member_status(MEMBER_A, ADMIN_A).get("state") == "connected"
          and member_status(MEMBER_B, ADMIN_B).get("state") == "connected")

    def requests_refused(uk):
        out, da, db = burst(uk, MODEL_A, n=2)
        check("model A through the hub is refused while members are pending (503), no member Ollama used",
              all(s == 503 for s, _ in out) and da == 0 and db == 0, (out, da, db))
    with_user_key(requests_refused)

    for mid in (a_id, b_id):
        s, raw = hub("POST", "/v1/admin/federation/members/approve", HUB_ADMIN, {"member_id": mid, "trust": "trusted"})
        check("admin approves a member at level trusted", s == 200 and js(raw).get("status") == "approved", (s, raw[:120]))
    s, _ = hub("POST", "/v1/admin/federation/members/approve", HUB_ADMIN, {"member_id": "0" * 40, "trust": "trusted"})
    check("approving an unknown member id is 404", s == 404, s)
    s, _ = hub("POST", "/v1/admin/federation/members/approve", HUB_ADMIN, {"member_id": a_id, "trust": "private"})
    check("approving at level private is refused (400)", s == 400, s)


def phase_routed():
    a_id, b_id, _, _ = member_ids()
    want = sorted([entry(a_id, "trusted"), entry(b_id, "public")])
    online = wait_for(lambda: (lambda e: e if e == want else None)(hub_online_entries()))
    check("A has one trusted entry, B one public entry (B's nodes are public), nothing else",
          online == want, hub_online_entries())
    m = hub_members()
    check("the hub records B's approval as trusted while its entry is public (effective trust)",
          m.get(b_id, {}).get("trust") == "trusted" and m.get(b_id, {}).get("entries") == [entry(b_id, "public")],
          m.get(b_id, {}).get("entries"))
    check("capacity is labelled self_reported", m.get(a_id, {}).get("verification") == "self_reported")
    done_a, done_b = completed(MEMBER_A, ADMIN_A), completed(MEMBER_B, ADMIN_B)

    def routed(uk):
        out, da, db = burst(uk, MODEL_A, "trusted")
        check(f"model A at level trusted: {REQUESTS} answers, every one from member A's Ollama",
              all(s == 200 and t.strip() for s, t in out) and da == REQUESTS and db == 0, (out, da, db))
        s, text = chat(uk, MODEL_A, "trusted", stream=True)
        check("model A streamed through the hub ends with [DONE]",
              s == 200 and "data: [DONE]" in text and '"content"' in text, (s, text[-160:]))
        out, da, db = burst(uk, MODEL_B)
        check(f"model B at level public: {REQUESTS} answers, every one from member B's Ollama",
              all(s == 200 and t.strip() for s, t in out) and db == REQUESTS and da == 0, (out, da, db))
        out, da, db = burst(uk, MODEL_B, "trusted", n=2)
        check("model B at level trusted is refused (503) and never reaches member B",
              all(s == 503 for s, _ in out) and db == 0 and da == 0, (out, da, db))
        tools = {"tools": [{"type": "function", "function": {"name": "f", "parameters": {"type": "object"}}}]}
        ga, gb = generations(MOCK_A), generations(MOCK_B)
        s, _ = chat(uk, MODEL_A, "trusted", tools)
        check("a request with tools is not sent to any member (plain chat only)",
              s != 200 and generations(MOCK_A) == ga and generations(MOCK_B) == gb, s)
        s, _ = chat(uk, "no-such-model:1b")
        check("an unknown model is not served", s in (400, 404, 503), s)
    with_user_key(routed)
    # The stream counts as one more completed request for A.
    check("member A counts the requests it completed", completed(MEMBER_A, ADMIN_A) - done_a >= REQUESTS + 1,
          (done_a, completed(MEMBER_A, ADMIN_A)))
    check("member B counts the requests it completed", completed(MEMBER_B, ADMIN_B) - done_b >= REQUESTS,
          (done_b, completed(MEMBER_B, ADMIN_B)))


def phase_revoke():
    a_id, b_id, _, _ = member_ids()
    s, raw = hub("DELETE", "/v1/admin/federation/members/" + b_id, HUB_ADMIN)
    check("admin revokes member B", s == 200 and js(raw).get("status") == "revoked", (s, raw[:120]))
    online = wait_for(lambda: (lambda e: e if e == [entry(a_id, "trusted")] else None)(hub_online_entries()))
    check("B's entry leaves routing, A's stays", online == [entry(a_id, "trusted")], hub_online_entries())

    def after(uk):
        out, da, db = burst(uk, MODEL_B, n=2)
        check("model B gets 503 after the revocation, member B's Ollama unused",
              all(s == 503 for s, _ in out) and db == 0, (out, db))
        out, da, db = burst(uk, MODEL_A, "trusted", n=2)
        check("model A is still served by member A", all(s == 200 and t.strip() for s, t in out) and da == 2, (out, da))
    with_user_key(after)
    b_state = wait_for(lambda: (lambda st: st if st.get("state") not in ("connected", None) else None)(
        member_status(MEMBER_B, ADMIN_B)), 60) or {}
    check("member B's link is no longer connected", b_state.get("state") in ("disconnected", "starting"), b_state.get("state"))
    m = hub_members()
    check("the hub lists B as revoked and A as approved",
          m.get(b_id, {}).get("status") == "revoked" and m.get(a_id, {}).get("status") == "approved",
          (m.get(a_id, {}).get("status"), m.get(b_id, {}).get("status")))


def phase_restart():
    a_id, b_id, _, _ = member_ids()
    online = wait_for(lambda: (lambda e: e if e == [entry(a_id, "trusted")] else None)(hub_online_entries()), 120)
    check("after the hub restart A is routed again with its approval kept", online == [entry(a_id, "trusted")],
          hub_online_entries())
    m = hub_members()
    check("the members file kept A approved (trusted) and B revoked",
          m.get(a_id, {}).get("status") == "approved" and m.get(a_id, {}).get("trust") == "trusted"
          and m.get(b_id, {}).get("status") == "revoked" and not m.get(b_id, {}).get("connected"),
          {k[:8]: (v.get("status"), v.get("connected")) for k, v in m.items()})

    def after(uk):
        out, da, db = burst(uk, MODEL_A, "trusted", n=2)
        check("model A is served by member A after the restart", all(s == 200 and t.strip() for s, t in out) and da == 2,
              (out, da))
        out, da, db = burst(uk, MODEL_B, n=2)
        check("model B still gets 503 (B stays revoked)", all(s == 503 for s, _ in out) and db == 0, (out, db))
    with_user_key(after)


def main() -> int:
    {"setup": phase_setup, "pending": phase_pending, "routed": phase_routed, "revoke": phase_revoke,
     "restart": phase_restart}[PHASE]()
    passed = sum(results)
    print(f"{passed}/{len(results)} checks passed", flush=True)
    return 0 if results and all(results) else 1


if __name__ == "__main__":
    sys.exit(main())
