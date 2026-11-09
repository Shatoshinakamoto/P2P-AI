"""Restart and key-rotation smoke test (TEST ONLY) for deploy/compose.yml + deploy/compose.restart.yml.

scripts/p2p.py docker-restart (docs/commands/p2p-docker-restart.md) runs it once per phase (SMOKE_PHASE) and
changes the stack in between:
  before               the node is online; a user key is created and kept for the later phases; a chat
                       request is served by the node's mock Ollama. Prints PEER=<the node's 6 hex suffix>.
  gateway-restarted    the gateway was restarted with its volumes: the node is back under the same name,
                       the gateway's node key is unchanged, and the user key from before still works
                       (GATEWAY_STATE_FILE).
  gateway-key-rotated  the gateway's node-signing key was deleted and the gateway started again with a
                       new one. The node still trusts the old key, so it must refuse the new gateway's
                       jobs: requests fail with 5xx and nothing reaches its Ollama (fail closed).
  node-restarted       the node was restarted and read the new key: same name (same identity), served again.
  node-key-rotated     the node's identity key was deleted and the node started again: it is a new peer
                       (another name), the old record is not online, exactly one node is, and it serves.
                       The user key is revoked at the end of this phase.
In every phase after the first, once the node is attached again, the mock Ollama's generation count must
equal the count at the end of the previous phase: no job ran while the stack was changed, so a restart
never replays a stale or refused job.

The user key, its id, the gateway's public key and the generation count are kept between phases in an
owner-only file on the per-run volume mounted at /data (SMOKE_STATE_FILE); `down --volumes` removes it with
the project. Exit 0 only if every check passes.

Env: SMOKE_GATEWAY, GATEWAY_ADMIN_KEY, SMOKE_MODEL, SMOKE_NODE_NAME, SMOKE_MOCK_OLLAMA_URL as for
deploy/smoke.py (its helpers are reused), SMOKE_NODE_PORT_URL (default http://gateway:8090), SMOKE_PHASE,
SMOKE_PEER (6 lowercase hex, required after `before`), SMOKE_STATE_FILE (default /data/smoke-restart.json).

Security: a test client for a private compose network. Inputs are allow-list checked (phase, peer suffix);
URLs are http(s) without user info (CWE-20). The admin key and the user key are sent only as bearer
headers and never printed (CWE-532); the user key is stored only in a 0600 file on a per-run volume,
written through a new temporary file and an atomic rename, never through an existing file or link
(CWE-59, CWE-732, CWE-367), and revoked in the last phase. Every response read is bounded (CWE-400).
Only the gateway's PUBLIC key is read and compared, never a private one.
"""
import contextlib
import json
import os
import re
import sys
import tempfile
import time
import urllib.error
import urllib.request

import smoke
from smoke import ADMIN, call, check, js, pace

PHASES = ("before", "gateway-restarted", "gateway-key-rotated", "node-restarted", "node-key-rotated")
HEX6_RE = re.compile(r"[0-9a-f]{6}")
HEX64_RE = re.compile(r"[0-9a-f]{64}")
# A key id as the gateway returns it; checked before it becomes part of a URL path (CWE-20).
KEY_ID_RE = re.compile(r"[A-Za-z0-9_-]{1,64}")
# How long a phase waits for the node to attach again. The node's reconnect backoff doubles up to 60 s,
# and the old record of a rotated node goes offline after the gateway's 30 s heartbeat timeout.
WAIT_S = 120
# Heartbeats (1 s each in compose.yml) to wait after the node is back before the stale-job check, so a
# job the gateway still held would have been delivered by then.
SETTLE_S = 3
MAX_READ = 1 << 16
PHASE = os.environ.get("SMOKE_PHASE", "").strip()
# SECURITY: allow-list of the phases (CWE-20).
if PHASE not in PHASES:
    print("SMOKE_PHASE must be one of: " + ", ".join(PHASES), file=sys.stderr)
    sys.exit(2)
PEER = os.environ.get("SMOKE_PEER", "").strip()
# SECURITY: exactly 6 lowercase hex characters, so the value cannot widen the name match (CWE-20).
if PHASE != "before" and not HEX6_RE.fullmatch(PEER):
    print("SMOKE_PEER is missing or invalid", file=sys.stderr)
    sys.exit(2)
NODE_PORT = smoke._http_url("SMOKE_NODE_PORT_URL", os.environ.get("SMOKE_NODE_PORT_URL", "http://gateway:8090"))
STATE = os.environ.get("SMOKE_STATE_FILE", "/data/smoke-restart.json")
MOCK = smoke.MOCK_OLLAMA_URL
NAME = smoke.LIVE_NODE_NAME
MODEL = smoke.MODEL


def suffix(n):
    """The 6 hex characters after ``<SMOKE_NODE_NAME>-`` in a node record's name, or None.

    The gateway names an attached node ``<P2P_NODE_NAME>-<first 6 hex of its peer id>``, so the suffix
    tells two identities apart. Records of other names are ignored.
    """
    name = str(n.get("name", "")) if isinstance(n, dict) else ""
    rest = name[len(NAME) + 1:] if name.startswith(NAME + "-") else ""
    return rest if HEX6_RE.fullmatch(rest) else None


def online(recs):
    """The records in ``recs`` that the gateway shows online."""
    return [n for n in recs if n.get("online")]


def nodes():
    """(status, records of this smoke's node name) from the admin-only GET /v1/status."""
    s, raw = call("GET", "/v1/status", ADMIN)
    body = js(raw)
    recs = body.get("nodes") if isinstance(body, dict) else None
    return s, [n for n in recs or [] if suffix(n)]


def wait_nodes(want):
    """Poll /v1/status once a second until want(records) holds or WAIT_S passes; return the last records."""
    recs = []
    for _ in range(WAIT_S):
        s, recs = nodes()
        if s == 200 and want(recs):
            break
        time.sleep(1)
    return recs


def gateway_key():
    """The gateway's PUBLIC node key from GET /v1/node/identity (public information), or "" on error."""
    try:
        with urllib.request.urlopen(NODE_PORT + "/v1/node/identity", timeout=10) as r:
            body = js(r.read(MAX_READ))  # SECURITY: bounded read (CWE-400)
    except (OSError, urllib.error.URLError):
        return ""
    return str(body.get("gateway_public_key_hex", "")) if isinstance(body, dict) else ""


def generations():
    """The mock Ollama's generation count for SMOKE_MODEL, or None without SMOKE_MOCK_OLLAMA_URL.

    Only a request with text counts; the node loading or unloading a model does not (deploy/mock_ollama.py).
    """
    if not MOCK:
        return None
    stats = smoke.mock_stats() or {}
    return (stats.get("generations") or {}).get(MODEL)


def chat(key):
    """One non-streaming chat request with the user key; return (status, answer text)."""
    pace()
    s, raw = call("POST", "/v1/chat/completions", key,
                  {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False})
    body = js(raw)
    choices = body.get("choices") if isinstance(body, dict) else None
    first = (choices or [{}])[0]
    txt = ((first.get("message") if isinstance(first, dict) else None) or {}).get("content", "")
    return s, str(txt)


def served(key, label):
    """One chat request that must be answered, and by exactly one generation in the node's Ollama."""
    g0 = generations()
    s, txt = chat(key)
    g1 = generations()
    check(f"{label}: a chat request is answered", s == 200 and txt.strip(), s)
    if g0 is not None:
        check(f"{label}: by the node's Ollama, once", g1 == g0 + 1, (g0, g1))


def write_state(obj):
    """Replace SMOKE_STATE_FILE with ``obj`` as JSON.

    Security: the data goes to a new temporary file in the same directory (mkstemp: O_EXCL, mode 0600,
    unique name), which is then renamed over the old file. An existing file or a planted link is never
    opened for writing, and the file is never readable by others (CWE-59, CWE-367, CWE-732).
    """
    fd, tmp = tempfile.mkstemp(prefix=".smoke-restart-", suffix=".tmp", dir=os.path.dirname(STATE) or ".")
    done = False
    try:
        with os.fdopen(fd, "w", encoding="ascii") as f:
            json.dump(obj, f)
        os.replace(tmp, STATE)
        done = True
    finally:
        if not done:
            # The temporary copy holds the user key too: never leave it behind (CWE-459).
            with contextlib.suppress(OSError):
                os.unlink(tmp)


def load_state():
    """The state the previous phases wrote, or {} if it is missing or unreadable."""
    try:
        with open(STATE, encoding="ascii") as f:
            st = json.load(f)
    except (OSError, ValueError):
        return {}
    return st if isinstance(st, dict) else {}


def no_stale_jobs(st):
    """Check that nothing reached the node's Ollama since the previous phase ended.

    Called once the node is attached again, after SETTLE_S heartbeats. A job the gateway kept from before
    the restart (or a refused job it retried) would show up as an extra generation here.
    """
    if st.get("generations") is None:
        return
    time.sleep(SETTLE_S)
    g = generations()
    check("no job ran while the stack was changed (no stale or refused job was replayed)",
          g == st["generations"], (st["generations"], g))


def phase_before():
    """First phase: one node online, a user key that later phases reuse, one served request."""
    recs = wait_nodes(lambda r: len(online(r)) == 1)
    on = online(recs)
    check("the node is online, as the only node", len(on) == 1 and len(recs) == 1, recs)
    gk = gateway_key()
    check("the gateway publishes a node key", HEX64_RE.fullmatch(gk) is not None)
    s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "smoke-restart", "monthly_token_cap": 100000})
    body = js(raw)
    k = body if isinstance(body, dict) else {}
    check("admin creates the user key kept for the later phases", s in (200, 201) and k.get("key") and k.get("id"), s)
    if k.get("key") and k.get("id"):
        st = {"key": k["key"], "id": k["id"], "gateway_key": gk}
        write_state(st)
        served(k["key"], "before")
        st["generations"] = generations()
        write_state(st)
    if on and suffix(on[0]):
        print("PEER=" + suffix(on[0]), flush=True)


def back_under_same_name():
    """Wait until the node with the first phase's name is online again, as the only record."""
    recs = wait_nodes(lambda r: any(n.get("online") and suffix(n) == PEER for n in r))
    check("the node is online again under the same name (same identity, new session)",
          any(n.get("online") and suffix(n) == PEER for n in recs) and len(recs) == 1, recs)


def phase_gateway_restarted(st):
    """After a gateway restart with its volumes: same node identity, same gateway key, same user key."""
    back_under_same_name()
    no_stale_jobs(st)
    check("the gateway's node key is unchanged after a restart", gateway_key() == st.get("gateway_key"))
    served(st["key"], "after the gateway restart, with the user key created before it")


def phase_gateway_key_rotated(st):
    """After a new gateway key: the node, which still trusts the old one, refuses every job (fail closed)."""
    gk = gateway_key()
    check("the gateway has a new node key", HEX64_RE.fullmatch(gk) is not None and gk != st.get("gateway_key"))
    back_under_same_name()
    no_stale_jobs(st)
    g0 = generations()
    out = [chat(st["key"])[0] for _ in range(2)]
    g1 = generations()
    check("a node that still trusts the old key refuses the new gateway's jobs (5xx)",
          all(500 <= s < 600 for s in out), out)
    if g0 is not None:
        check("nothing reached the node's Ollama", g1 == g0, (g0, g1))


def phase_node_restarted(st):
    """After a node restart: it read the new gateway key, kept its identity, and serves again."""
    back_under_same_name()
    no_stale_jobs(st)
    served(st["key"], "after the node restart with the new gateway key")


def phase_node_key_rotated(st):
    """After a new node identity key: a new peer serves, and the old identity's record stays offline."""
    def one_new(r):
        on = online(r)
        return len(on) == 1 and suffix(on[0]) != PEER and not any(n.get("online") and suffix(n) == PEER for n in r)
    recs = wait_nodes(one_new)
    on = online(recs)
    check("after a new identity key the node is a new peer (another name)", len(on) == 1 and suffix(on[0]) != PEER, recs)
    check("the old identity's record is not online", not any(n.get("online") and suffix(n) == PEER for n in recs), recs)
    no_stale_jobs(st)
    served(st["key"], "with the new node identity")


def main() -> int:
    """Run SMOKE_PHASE; return 0 if every check passed, 1 if one failed, 2 on a usage error."""
    if not ADMIN or not MODEL:
        print("GATEWAY_ADMIN_KEY and SMOKE_MODEL are required", file=sys.stderr)
        return 2
    print(f"restart smoke, phase {PHASE}", flush=True)
    s, raw = call("GET", "/health")
    check("gateway health", s == 200, raw)
    if PHASE == "before":
        phase_before()
    else:
        st = load_state()
        check("the user key from the first phase is available", bool(st.get("key")))
        try:
            if st.get("key"):
                {"gateway-restarted": phase_gateway_restarted, "gateway-key-rotated": phase_gateway_key_rotated,
                 "node-restarted": phase_node_restarted, "node-key-rotated": phase_node_key_rotated}[PHASE](st)
                st["generations"] = generations()
                write_state(st)
        finally:
            # SECURITY: the user key is revoked and its only copy removed in the last phase.
            if PHASE == "node-key-rotated" and KEY_ID_RE.fullmatch(str(st.get("id", ""))):
                s, _ = call("DELETE", f"/v1/admin/keys/{st['id']}", ADMIN)
                check("user key revoked", s == 200, s)
                try:
                    os.unlink(STATE)
                except OSError:
                    pass
    print(f"{sum(smoke.results)}/{len(smoke.results)} checks passed")
    return 0 if all(smoke.results) else 1


if __name__ == "__main__":
    sys.exit(main())
