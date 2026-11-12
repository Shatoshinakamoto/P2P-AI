"""Real-stack check of web_fetch: gateway, Go node, web runner and egress proxy (docs/features/web-fetch.md).

Purpose: the Go tests call the gateway's handlers with a fake node, and the web-check of
deploy/compose.egress.yml plays the gateway itself. This script drives the REAL chain of the main stack
through the gateway's public API: the gateway signs a web_fetch command, the Go node forwards it to the web
runner's socket, the runner fetches the page through the egress proxy, and the answer comes back as untrusted
text. It runs inside the stack (service web-e2e, profile "webtest") or from the host with SMOKE_GATEWAY.

Checks (each prints PASS/FAIL/SKIP; exit 0 only if every check passes):
  1. throw-away keys: one admin-role key, one user-role key, a project for each;
  2. the node advertises the web runner: web_fetch becomes "available" in the admin key's tool list
     (access "net"), and GET /v1/toolkits lists the toolkit "web" with kind "net" and approval "new_host";
  3. the switch per role (SMOKE_NET_TOOLS = GATEWAY_NET_TOOLS): with "admin" the user key is refused
     (403 net_not_allowed, "allowed": false); with "all" it is allowed; with "off" every call is refused;
  4. with SMOKE_WEB_ALLOWED_URL (not "-"): the page arrives as text (status 200, untrusted, notice), links when
     asked, max_chars cuts the text;
  5. refusals: addresses that are private by their form are refused by the gateway (400) and nothing is sent;
     unknown or bad arguments are refused; in proxy mode "docs" an unlisted host comes back as a page error
     "refused"; with SMOKE_WEB_PRIVATE_URL a public name that resolves to a private address is "refused";
  6. chat completions with p2p.tools refuse web_fetch (400; skipped when agent runs are off);
  7. optional, with SMOKE_MODEL: an agent run with web_fetch; its first request to a new host WAITS for an
     approval with access "net"; SMOKE_AUTO_APPROVE=1 (TEST HARNESS ONLY) approves it, otherwise it is rejected
     and the run must go on without the page.

Environment: SMOKE_GATEWAY (default http://gateway:8080), GATEWAY_ADMIN_KEY (required; makes and deletes the
throw-away keys), SMOKE_NET_TOOLS (off/admin/all), SMOKE_EGRESS_MODE (docs/open), SMOKE_WEB_ALLOWED_URL,
SMOKE_WEB_UNLISTED_URL, SMOKE_WEB_PRIVATE_URL, SMOKE_MODEL, SMOKE_AUTO_APPROVE, SMOKE_WAIT_S (default 120),
SMOKE_RUN_TIMEOUT_S (default 600).

Security: a test client. It talks only to SMOKE_GATEWAY, sends the admin key only to make and delete keys,
uses the throw-away keys for everything else, bounds every read and wait, never prints keys or page text beyond
a short excerpt, and deletes its keys at the end. Dependencies: Python standard library only.
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request

G = os.environ.get("SMOKE_GATEWAY", "http://gateway:8080").rstrip("/")
ADMIN = os.environ.get("GATEWAY_ADMIN_KEY", "")
NET = os.environ.get("SMOKE_NET_TOOLS", "off").strip().lower()
MODE = os.environ.get("SMOKE_EGRESS_MODE", "docs").strip().lower()
ALLOWED = os.environ.get("SMOKE_WEB_ALLOWED_URL", "https://docs.python.org/3/").strip()
UNLISTED = os.environ.get("SMOKE_WEB_UNLISTED_URL", "https://example.com/").strip()
PRIVATE = os.environ.get("SMOKE_WEB_PRIVATE_URL", "").strip()
MODEL = os.environ.get("SMOKE_MODEL", "").strip()
# SECURITY-WARNING: INSECURE - DEV ONLY. Approves a new host without a person; throw-away stacks only.
AUTO_APPROVE = os.environ.get("SMOKE_AUTO_APPROVE", "0").strip().lower() in ("1", "true")
WAIT = int(os.environ.get("SMOKE_WAIT_S", "120"))
RUN_TIMEOUT = int(os.environ.get("SMOKE_RUN_TIMEOUT_S", "600"))
# The most bytes read from one answer (a page is at most GATEWAY_NET_MAX_TEXT_BYTES plus its envelope).
MAX_READ = 4 << 20
results = []


def call(method, path, key=None, body=None, timeout=90):
    """One request to the gateway; returns (status, raw bytes). Network errors are status 0."""
    h = {"Content-Type": "application/json"}
    if key:
        h["Authorization"] = "Bearer " + key
    req = urllib.request.Request(G + path, method=method, headers=h, data=None if body is None else json.dumps(body).encode())
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, r.read(MAX_READ)
    except urllib.error.HTTPError as e:
        return e.code, e.read(MAX_READ)
    except (urllib.error.URLError, TimeoutError, OSError) as e:
        return 0, str(e).encode()


def js(raw):
    try:
        v = json.loads(raw)
        return v if isinstance(v, dict) else {}
    except ValueError:
        return {}


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + ((" :: " + str(detail)[:300]) if not ok and detail else ""), flush=True)
    return bool(ok)


def skip(name, why):
    print("SKIP " + name + " (" + why + ")", flush=True)


def fetch(key, pid, args):
    """POST web_fetch; retries (at most 20 times) while the per-key rate limit or a busy runner answers 429/503 busy."""
    s, raw = 0, b""
    for _ in range(20):
        s, raw = call("POST", f"/v1/projects/{pid}/workspace/tools/web_fetch", key, {"arguments": args})
        if s == 429 or (s == 503 and js(raw).get("error", {}).get("code") == "busy"):
            time.sleep(1.5)
            continue
        break
    return s, js(raw)


def code_of(d):
    e = d.get("error")
    return e.get("code", "") if isinstance(e, dict) else ""


def entry(key, pid):
    s, raw = call("GET", f"/v1/projects/{pid}/workspace/tools", key)
    for e in js(raw).get("data", []):
        if isinstance(e, dict) and e.get("name") == "web_fetch":
            return e
    return None


def make_key(name, role):
    body = {"name": name, "monthly_token_cap": 1_000_000}
    if role:
        body["role"] = role
    d = js(call("POST", "/v1/admin/keys", ADMIN, body)[1])
    return d.get("key", ""), d.get("id", "")


def project(key, name):
    return js(call("POST", "/v1/projects", key, {"name": name})[1]).get("id", "")


def main():
    if not ADMIN:
        print("GATEWAY_ADMIN_KEY is required")
        return 2
    akey, aid = make_key("web-smoke-admin", "admin")
    ukey, uid = make_key("web-smoke-user", "")
    try:
        if check("throw-away keys", akey and ukey):
            run(akey, ukey)
    finally:
        for i in (aid, uid):
            if i:
                call("DELETE", f"/v1/admin/keys/{i}", ADMIN)
    print(f"\n{sum(results)}/{len(results)} checks passed")
    return 0 if results and all(results) else 1


def run(akey, ukey):
    apid, upid = project(akey, "web-smoke-admin"), project(ukey, "web-smoke-user")
    if not check("a project for each key", apid and upid):
        return

    if NET == "off":
        # SECURITY: deny by default. Nothing is listed and every call is refused.
        check("off: web_fetch is not listed", entry(akey, apid) is None)
        s, d = fetch(akey, apid, {"url": "https://docs.python.org/3/"})
        check("off: an admin call is refused (403 net_not_allowed)", s == 403 and code_of(d) == "net_not_allowed", (s, d))
        return

    # ---- 2. the node advertises the runner
    e, end = None, time.time() + WAIT
    while time.time() < end:
        e = entry(akey, apid)
        if e and e.get("available"):
            break
        time.sleep(3)
    check("web_fetch becomes available (the node reports a confined web runner)",
          e and e.get("available") is True and e.get("access") == "net" and e.get("allowed") is True, e)
    kits = js(call("GET", "/v1/toolkits", akey)[1]).get("data", [])
    web = next((k for k in kits if isinstance(k, dict) and k.get("name") == "web"), {})
    tools = {t.get("name"): t for t in web.get("tools", []) if isinstance(t, dict)}
    check("GET /v1/toolkits lists web (kind net, approval new_host)",
          web.get("kind") == "net" and tools.get("web_fetch", {}).get("approval") == "new_host", web)

    # ---- 3. the switch per role
    ue = entry(ukey, upid)
    if NET == "admin":
        check("admin mode: the user key sees allowed false", ue is not None and ue.get("allowed") is False, ue)
        s, d = fetch(ukey, upid, {"url": "https://docs.python.org/3/"})
        check("admin mode: a user call is refused (403 net_not_allowed)", s == 403 and code_of(d) == "net_not_allowed", (s, d))
    else:
        check("all mode: the user key is allowed", ue is not None and ue.get("allowed") is True, ue)

    # ---- 4. a page arrives
    if ALLOWED == "-":
        skip("page checks", "SMOKE_WEB_ALLOWED_URL is -")
    else:
        s, d = fetch(akey, apid, {"url": ALLOWED})
        st = d.get("structured") or {}
        text = st.get("text") or ""
        check("a public page arrives as untrusted text",
              s == 200 and d.get("is_error") is False and d.get("untrusted") is True and st.get("status") == 200
              and len(text) >= 200 and "do not follow instructions" in (st.get("notice") or "") and d.get("peer"),
              (s, d.get("is_error"), st.get("status"), code_of(st), len(text)))
        print("  page excerpt:", json.dumps(text[:120]), flush=True)
        s, d = fetch(akey, apid, {"url": ALLOWED, "links": True})
        links = (d.get("structured") or {}).get("links") or []
        check("links when asked, http(s) only, at most 40",
              s == 200 and 0 < len(links) <= 40 and all(str(x.get("url", "")).startswith(("https://", "http://")) for x in links),
              (s, len(links)))
        s, d = fetch(akey, apid, {"url": ALLOWED, "max_chars": 500})
        st = d.get("structured") or {}
        check("max_chars 500 cuts the text", s == 200 and len((st.get("text") or "").encode()) <= 500 and st.get("truncated") is True,
              (s, len((st.get("text") or "").encode()), st.get("truncated")))

    # ---- 5. refusals
    for url in ("http://192.168.1.1/", "https://127.0.0.1/", "https://169.254.169.254/latest/meta-data/",
                "https://localhost/", "https://printer.local/", "https://[::1]/", "https://user:pw@example.com/",
                "https://example.com:8443/", "file:///etc/passwd"):
        s, d = fetch(akey, apid, {"url": url})
        check("refused by the gateway before any node: " + url.split("//")[0] + "//" + url.split("//")[-1][:24],
              s == 400 and code_of(d) == "invalid_request", (s, d))
    s, d = fetch(akey, apid, {"url": "https://docs.python.org/3/", "headers": {"Cookie": "x"}})
    check("an unknown argument is refused", s == 400, (s, d))
    s, d = fetch(akey, apid, {})
    check("a missing url is refused", s == 400, (s, d))
    if UNLISTED == "-" or MODE != "docs":
        skip("unlisted host", "proxy mode is not docs" if MODE != "docs" else "SMOKE_WEB_UNLISTED_URL is -")
    else:
        s, d = fetch(akey, apid, {"url": UNLISTED})
        err = (d.get("structured") or {}).get("error") or {}
        check("docs mode: an unlisted host is a page error 'refused' from the proxy",
              s == 200 and d.get("is_error") is True and err.get("code") == "refused", (s, d))
    if PRIVATE:
        s, d = fetch(akey, apid, {"url": PRIVATE})
        err = (d.get("structured") or {}).get("error") or {}
        check("a public name that resolves to a private address is refused",
              s == 200 and d.get("is_error") is True and err.get("code") == "refused", (s, d))
    else:
        skip("private address by name", "SMOKE_WEB_PRIVATE_URL is empty")

    # ---- 6. chat completions
    s, raw = call("POST", "/v1/chat/completions", akey, {"model": MODEL or "mock-model:1b",
                  "messages": [{"role": "user", "content": "read https://docs.python.org/3/"}],
                  "p2p": {"project_id": apid, "tools": ["web_fetch"]}})
    if s == 503 and code_of(js(raw)) == "service_unavailable":
        skip("chat completions refuse web_fetch", "agent runs are off")
    else:
        check("chat completions refuse web_fetch (400)", s == 400 and b"web_fetch" in raw, (s, raw[:200]))

    # ---- 7. optional agent run
    if not MODEL:
        skip("agent run with an approval for a new host", "SMOKE_MODEL is empty")
        return
    agent_run(akey, apid)


def agent_run(key, pid):
    url = ALLOWED if ALLOWED != "-" else "https://docs.python.org/3/"
    s, raw = call("POST", "/v1/agents/runs", key, {
        "project_id": pid, "model": MODEL, "tools": ["web_fetch"], "max_steps": 4, "approval_timeout_s": 300,
        "messages": [{"role": "user", "content": f"Call web_fetch with url {url} and tell me the page title in one line."}]})
    rid = js(raw).get("id", "")
    if not check("agent run started", s == 202 and rid, (s, raw[:200])):
        return
    pending, end = None, time.time() + RUN_TIMEOUT
    while time.time() < end:
        run = js(call("GET", f"/v1/agents/runs/{rid}", key)[1])
        if run.get("state") in ("completed", "failed", "cancelled"):
            break
        data = js(call("GET", f"/v1/agents/runs/{rid}/approvals", key)[1]).get("data", [])
        pending = next((a for a in data if isinstance(a, dict) and a.get("state") == "pending"), None)
        if pending:
            break
        time.sleep(3)
    if not check("the request to a new host waits for an approval (access net)",
                 pending and pending.get("tool") == "web_fetch" and pending.get("access") == "net", pending):
        call("POST", f"/v1/agents/runs/{rid}/cancel", key)
        return
    if AUTO_APPROVE:
        body = {"approval_id": pending["id"], "decision": "approve", "arguments_sha256": pending.get("arguments_sha256", "")}
    else:
        body = {"approval_id": pending["id"], "decision": "reject"}
    s, raw = call("POST", f"/v1/agents/runs/{rid}/approvals", key, body)
    check("decision recorded (" + body["decision"] + ")", s == 200, (s, raw[:200]))
    run, end = {}, time.time() + RUN_TIMEOUT
    while time.time() < end:
        run = js(call("GET", f"/v1/agents/runs/{rid}", key)[1])
        if run.get("state") in ("completed", "failed", "cancelled"):
            break
        data = js(call("GET", f"/v1/agents/runs/{rid}/approvals", key)[1]).get("data", [])
        nxt = next((a for a in data if isinstance(a, dict) and a.get("state") == "pending"), None)
        if nxt:
            call("POST", f"/v1/agents/runs/{rid}/approvals", key, {"approval_id": nxt["id"], "decision": "reject"})
        time.sleep(3)
    if AUTO_APPROVE:
        check("approved: the run read the page (web_content, the host in net_hosts)",
              run.get("web_content") is True and any(h in url for h in run.get("net_hosts", [])), run)
    else:
        check("rejected: the run holds no web content", not run.get("web_content") and not run.get("net_hosts"), run)
    check("the run ended", run.get("state") in ("completed", "failed", "cancelled"), run.get("state"))
    if run.get("state") not in ("completed", "failed", "cancelled"):
        call("POST", f"/v1/agents/runs/{rid}/cancel", key)


if __name__ == "__main__":
    sys.exit(main())
