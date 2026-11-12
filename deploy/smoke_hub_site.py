"""Federation Hub site smoke test (TEST ONLY) for deploy/compose.hub-site.yml, stdlib only.

Where it fits: platform roadmap slice 7j (docs/features/federation-design.md section 9.6).
scripts/p2p.py docker-hub-site (docs/commands/p2p-docker-hub-site.md) starts the federation test stack
(a hub and two member gateways, deploy/compose.federation.yml) plus the Federation Hub site
(deploy/Dockerfile.site), and runs this script in two phases (SMOKE_PHASE):

  site-setup  (before the site starts; the hub is up) the hub admin creates the two keys the site holds:
              a `monitor` key (reads four hub routes only) and a `user` key at min_trust trusted (pool
              requests). The monitor key is checked to be refused (403) on a write route. Four owner-only
              key files are written into the site's key volume: the site's own admin key, the two hub keys
              and the hub admin key (cluster changes from the site's web admin, an option the site offers).
  site        (after the federation phases pending and routed approved both members) the site answers over
              HTTPS verified with the run's CA for the name "site"; its hub view lists both members with
              kind, gateways and depth and the hub's placement summary; a cluster made and a member moved
              through the site reach the hub; a project chat through the site's pool path is answered by
              member A's Ollama; the hub then counts one active project and no admin answer of the hub
              holds a 32-hex project pseudonym or the site's project id. Then the discovery directory: it
              answers over verified HTTPS, lists the site's signed advertisement with its https endpoints, and
              refuses a changed copy and a non-JSON post.

Env: SMOKE_PHASE; SMOKE_HUB (https URL of the hub API), SMOKE_CA_FILE, FED_HUB_ADMIN_KEY, SITE_ADMIN_KEY;
site-setup only: SMOKE_SITE_KEYS_DIR; site only: SMOKE_SITE (https URL of the site), SMOKE_MODEL,
SMOKE_MOCK_A_URL, SMOKE_DIRECTORY (https URL of the directory).

Security:
  - TLS to the hub and the site is always verified against the run's CA with hostname checking, TLS 1.2
    minimum; verification is never turned off (CWE-295, NIST SC-8).
  - Every input is validated: the phase against an allow-list, URLs as http(s) with a host only, the key
    directory as an absolute existing path, the model name against the runtime's name alphabet (CWE-20,
    CWE-22).
  - Secrets go only into bearer headers or owner-only files created with O_EXCL|O_NOFOLLOW; nothing secret
    is printed (CWE-532, CWE-732, CWE-59).
  - The checks assert least privilege and privacy: the monitor key cannot write, and the hub never shows
    which project sent work (NIST AC-6, AC-4 as a test).
"""
import http.client
import json
import os
import re
import ssl
import sys
import time
import urllib.parse

PHASES = ("site-setup", "site")
MODEL_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}")
HEX40_RE = re.compile(r"[0-9a-f]{40}")
# A project pseudonym as a JSON string value: exactly 32 lowercase hex characters.
PSEUDONYM_RE = re.compile(rb'"[0-9a-f]{32}"')
WAIT_S = 90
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
    if len(v) < 16 or any(c.isspace() for c in v):
        fail_input(f"{name} is missing, shorter than 16 characters or has spaces")
    return v


PHASE = os.environ.get("SMOKE_PHASE", "").strip()
if PHASE not in PHASES:
    fail_input("SMOKE_PHASE must be one of: " + ", ".join(PHASES))
HUB = url_env("SMOKE_HUB", ("https",))
HUB_ADMIN = secret_env("FED_HUB_ADMIN_KEY")
SITE_ADMIN = secret_env("SITE_ADMIN_KEY")
CA_FILE = os.environ.get("SMOKE_CA_FILE", "").strip()
if not os.path.isabs(CA_FILE) or not os.path.isfile(CA_FILE):
    fail_input("SMOKE_CA_FILE must be an absolute path to the run's CA certificate")
# SECURITY: verified TLS with the run's CA only; hostname checking stays on (CWE-295, CWE-297).
TLS = ssl.create_default_context(cafile=CA_FILE)
TLS.minimum_version = ssl.TLSVersion.TLSv1_2
if PHASE == "site":
    SITE = url_env("SMOKE_SITE", ("https",))
    MODEL = os.environ.get("SMOKE_MODEL", "")
    if not MODEL_RE.fullmatch(MODEL):
        fail_input("SMOKE_MODEL must be a model name")
    MOCK_A = url_env("SMOKE_MOCK_A_URL", ("http",))
    DIRECTORY = url_env("SMOKE_DIRECTORY", ("https",))


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + ((" :: " + str(detail)[:200]) if not ok and detail else ""), flush=True)


def request(base, method, path, key=None, body=None, headers=None, timeout=60):
    """One HTTP(S) request; return (status, body bytes). Status 0 means no HTTP answer.

    Security: HTTPS uses the verified context above; the key goes only in the header; the body read is
    bounded to 8 MiB (CWE-400).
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
        return r.status, r.read(8 << 20)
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


def hub(method, path, key=HUB_ADMIN, body=None):
    return request(HUB, method, path, key, body)


def wait_for(fn, seconds=WAIT_S):
    """Call fn() once a second until it returns a true value or `seconds` pass; return the last value."""
    v = None
    for _ in range(seconds):
        v = fn()
        if v:
            return v
        time.sleep(1)
    return v


def write_secret(directory, name, value):
    """Write value to <directory>/<name>, owner-only, refusing an existing file or a symlink.

    Security: O_EXCL|O_NOFOLLOW with mode 0600 in one step (CWE-732, CWE-59, CWE-367); the name is one of
    the fixed names below and the directory absolute (CWE-22).
    """
    path = os.path.join(directory, name)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0), 0o600)
    with os.fdopen(fd, "w", encoding="ascii") as f:
        f.write(value + "\n")
    return os.stat(path).st_mode & 0o777


# ---- site-setup ------------------------------------------------------------------------------------------

def phase_site_setup():
    directory = os.environ.get("SMOKE_SITE_KEYS_DIR", "").strip()
    if not os.path.isabs(directory) or ".." in directory.split(os.sep) or not os.path.isdir(directory):
        fail_input("SMOKE_SITE_KEYS_DIR must be an absolute existing directory")
    s = wait_for(lambda: hub("GET", "/v1/admin/federation/hub")[0] == 200, 60)
    check("hub admin answers over verified HTTPS", s)
    s, raw = hub("POST", "/v1/admin/keys", body={"name": "site-monitor", "role": "monitor"})
    monitor = str(js(raw).get("key") or "")
    check("hub admin creates a monitor key", s == 201 and js(raw).get("role") == "monitor" and monitor, s)
    s, raw = hub("POST", "/v1/admin/keys", body={"name": "site-pool", "min_trust": "trusted", "monthly_token_cap": 100000})
    user = str(js(raw).get("key") or "")
    check("hub admin creates a pool user key (min_trust trusted)", s == 201 and user, s)
    if not monitor or not user:
        return
    # SECURITY (as a test): the monitor key reads and never writes (NIST AC-6).
    check("the monitor key reads the members list", hub("GET", "/v1/admin/federation/members", monitor)[0] == 200)
    check("the monitor key cannot create an enrollment token (403)",
          hub("POST", "/v1/admin/federation/tokens", monitor, {"label": "x"})[0] == 403)
    check("the monitor key cannot create an API key (403)",
          hub("POST", "/v1/admin/keys", monitor, {"name": "x"})[0] == 403)
    modes = [write_secret(directory, n, v) for n, v in (("site-admin.key", SITE_ADMIN), ("hub-monitor.key", monitor),
                                                         ("hub-user.key", user), ("hub-admin.key", HUB_ADMIN))]
    check("four owner-only key files for the site", modes == [0o600] * 4, [oct(m) for m in modes])


# ---- site ---------------------------------------------------------------------------------------------------

def site(method, path, key=SITE_ADMIN, body=None, headers=None, timeout=60):
    return request(SITE, method, path, key, body, headers, timeout)


def generations():
    s, raw = request(MOCK_A, "GET", "/mock/stats", timeout=10)
    g = js(raw).get("generations") if s == 200 else None
    return int((g or {}).get(MODEL, 0)) if isinstance(g, dict) else 0


def directory_checks():
    """The discovery directory: verified HTTPS, the site's signed advertisement in its list, forgeries refused.

    Security (as a test): the directory stores only adverts whose signature verifies (CWE-347), so a copy with one
    field changed is refused; it takes JSON only (415 otherwise).
    """
    s, _ = request(DIRECTORY, "GET", "/healthz", timeout=10)
    check("the directory answers over HTTPS verified for the name 'directory'", s == 200, s)
    s, raw = site("GET", "/v1/admin/decentralized")
    disc = js(raw)
    gid = str(disc.get("gateway_id") or "")
    check("the site has a discovery identity", s == 200 and disc.get("enabled") is True and gid, (s, list(disc)[:6]))

    def listed():
        st, body = request(DIRECTORY, "GET", "/v1/adverts", timeout=10)
        for text in (js(body).get("adverts") or []) if st == 200 else []:
            a = js(text) if isinstance(text, str) else {}
            if a.get("gateway_id") == gid:
                return text
        return None
    text = wait_for(listed, WAIT_S) if gid else None
    adv = js(text or "")
    check("the directory lists the site's signed advertisement", bool(text) and adv.get("sig"), gid)
    check("the advertisement names the site's https endpoints",
          (adv.get("endpoints") or {}).get("api") == SITE + "/" and (adv.get("endpoints") or {}).get("probe") == SITE + "/v1/probe",
          adv.get("endpoints"))
    st = js(site("GET", "/v1/admin/decentralized")[1])
    check("the site records a 200 from the directory",
          any(d.get("last_status") == 200 for d in (st.get("directories") or []) if isinstance(d, dict)), st.get("directories"))
    if adv:
        forged = dict(adv, contact="forged@example.invalid", seq=int(adv.get("seq") or 0) + 1)
        s, _ = request(DIRECTORY, "POST", "/v1/adverts", body=forged, timeout=10)
        check("a changed copy of the advertisement is refused (400)", s == 400, s)
    s, _ = request(DIRECTORY, "POST", "/v1/adverts", body={"x": 1}, headers={"Content-Type": "text/plain"}, timeout=10)
    check("a non-JSON post is refused (415)", s == 415, s)


def phase_site():
    up = wait_for(lambda: site("GET", "/", None)[0] == 200, 60)
    check("the site answers over HTTPS verified for the name 'site'", up)
    s, raw = hub("GET", "/v1/admin/federation/members")
    members = {m.get("member_id"): m for m in (js(raw).get("members") or []) if isinstance(m, dict)}
    approved = sorted(mid for mid, m in members.items() if m.get("status") == "approved" and HEX40_RE.fullmatch(str(mid)))
    check("the hub has two approved members", s == 200 and len(approved) == 2, (s, len(approved)))
    if len(approved) != 2:
        return

    def view():
        st, body = site("GET", "/v1/admin/hub")
        v = js(body)
        got = {m.get("member_id"): m for m in (v.get("members") or []) if isinstance(m, dict)}
        return v if st == 200 and v.get("ok") is True and set(approved) <= set(got) else None
    v = wait_for(view, 30) or {}
    vm = {m.get("member_id"): m for m in (v.get("members") or []) if isinstance(m, dict)}
    check("the site's hub view lists both members", bool(v), v.get("error"))
    check("each member shows kind go, one gateway, depth 0",
          all(vm.get(mid, {}).get("kind") == "go" and vm.get(mid, {}).get("gateways") == 1 and vm.get(mid, {}).get("depth") == 0
              for mid in approved), [(vm.get(m, {}).get("kind"), vm.get(m, {}).get("gateways")) for m in approved])
    check("the view carries the hub's placement summary and its clusters",
          isinstance(v.get("placement"), dict) and isinstance(v.get("clusters"), list), list(v)[:8])
    s, raw = site("GET", "/v1/admin/hub/what-if?projects=4")
    check("the site's what-if view answers", s == 200, s)

    # Cluster changes through the site's server (DGW_HUB_ADMIN_KEY_FILE), checked at the hub.
    s, _ = site("POST", "/v1/admin/hub/clusters", body={"name": "smoke-site", "label": "Smoke site"})
    check("a cluster made through the site", s in (200, 201), s)
    s, _ = site("POST", "/v1/admin/hub/members/cluster", body={"member_id": approved[0], "cluster": "smoke-site"})
    check("a member moved through the site", s == 200, s)
    s, raw = hub("GET", "/v1/admin/federation/clusters")
    cl = {c.get("name"): c for c in (js(raw).get("clusters") or []) if isinstance(c, dict)}
    check("the hub has the cluster with the moved member", approved[0] in (cl.get("smoke-site") or {}).get("members", []))
    s, _ = site("POST", "/v1/admin/hub/members/cluster", body={"member_id": approved[0], "cluster": ""})
    check("the member moved back out", s == 200, s)

    # A project chat through the pool: a site user key at level trusted, a project, one chat.
    s, raw = site("POST", "/v1/admin/keys", body={"name": "smoke-site-user", "min_trust": "trusted", "monthly_token_cap": 100000})
    user = str(js(raw).get("key") or "")
    check("the site admin creates a user key", s in (200, 201) and user, s)
    if not user:
        return
    s, raw = site("POST", "/v1/projects", user, {"name": "smoke", "instructions": "Answer briefly."})
    pid = str(js(raw).get("id") or "")
    check("the user creates a project", s == 201 and pid, s)
    before = generations()
    s, raw = site("POST", "/v1/chat/completions", user, {"project": pid, "model": MODEL, "stream": False,
                                                          "messages": [{"role": "user", "content": "hello pool"}]}, timeout=90)
    text = ((js(raw).get("choices") or [{}])[0].get("message") or {}).get("content", "")
    check("the project chat is answered through the hub's pool", s == 200 and isinstance(text, str) and text, (s, raw[:160]))
    check("member A's Ollama served it", generations() - before >= 1)

    # The hub counts the project and shows no pseudonym or project id anywhere.
    s, raw = hub("GET", "/v1/admin/federation/placement")
    p = js(raw)
    counted = sum(int(m.get("projects") or 0) for m in (p.get("members") or []) if isinstance(m, dict))
    check("the hub counts one active project", s == 200 and p.get("projects") == 1 and counted >= 1, (p.get("projects"), counted))
    leaks = []
    for path in ("/v1/admin/federation/hub", "/v1/admin/federation/members", "/v1/admin/federation/clusters",
                 "/v1/admin/federation/placement", "/v1/admin/usage"):
        body = hub("GET", path)[1]
        if PSEUDONYM_RE.search(body) or pid.encode() in body:
            leaks.append(path)
    check("no hub admin answer holds a project pseudonym or the project id", not leaks, leaks)
    directory_checks()


def main() -> int:
    {"site-setup": phase_site_setup, "site": phase_site}[PHASE]()
    passed = sum(results)
    print(f"{passed}/{len(results)} checks passed", flush=True)
    return 0 if results and all(results) else 1


if __name__ == "__main__":
    sys.exit(main())
