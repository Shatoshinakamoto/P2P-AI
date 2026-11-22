#!/usr/bin/env python3
"""End-to-end check: the website signs people in with a universal account and chats through a real gateway.

Purpose (ADR-030 phase A3, web): builds cmd/p2p-accounts and cmd/gateway, builds and starts the Next.js website
(P2P-AI-Web/TypeScript) with WEB_ACCOUNTS_* set, then plays a browser: "Sign in with a P2P-AI account" on the
website, the account service's sign-in page (CSRF, PKCE), the callback, a chat that the website sends to the
gateway with the person's own account token, sign-out (revokes at the home), and refusals (one-time password not
yet changed, a state from another browser, a replayed callback, a local password user with the same e-mail, an
account session ended at the home). Each check prints PASS or FAIL; the exit code is the number of failures.
Docs: docs/commands/web-accounts-e2e.md.

Inputs: none from the network; everything runs on 127.0.0.1.
Outputs: PASS/FAIL lines; a temporary folder (deleted at the end unless --keep).
Security notes:
  - SECURITY-WARNING: all three services run plain HTTP on 127.0.0.1 only (INSECURE — DEV ONLY); the website's
    loopback-http exception for WEB_ACCOUNTS_* and ACCOUNTS_WEB_CLIENTS is exactly what this exercises.
  - Every secret (admin keys, enrollment token, accounts key, data key) is random per run and reaches the services
    through the child environment or 0600 files only, never argv or output (CWE-214, CWE-532).
Dependencies: Go toolchain (go.mod toolchain), Node.js 24 with the website's node_modules (npm ci), Python 3.10+;
reuses scripts/account_service_smoke.py and scripts/gateway_accounts_e2e.py helpers.
"""
from __future__ import annotations

import argparse
import base64
import http.server
import json
import os
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import urllib.parse

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import account_service_smoke as smoke  # noqa: E402  (Client, b64u, free_port, start, stop)
import gateway_accounts_e2e as gwe  # noqa: E402  (FakeModel, build, secret_file, sign_in)

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WEB = os.path.join(ROOT, "P2P-AI-Web", "TypeScript")
GATEWAY_ID = "gw-web-accounts-e2e"
CLIENT_ID = "p2p-web-e2e"
FAILS = 0


class StreamingFakeModel(gwe.FakeModel):
    """Like gwe.FakeModel, but /api/chat answers as NDJSON chunks (the website asks the gateway to stream)."""

    def do_POST(self):  # noqa: N802
        n = int(self.headers.get("Content-Length") or 0)
        self.rfile.read(min(n, 1 << 20))  # SECURITY: bounded read (CWE-400)
        lines = [{"model": "m", "message": {"role": "assistant", "content": "hello from the fake model"}, "done": False},
                 {"model": "m", "message": {"role": "assistant", "content": ""}, "done": True, "done_reason": "stop",
                  "prompt_eval_count": 7, "eval_count": 5}]
        b = b"".join(json.dumps(x).encode() + b"\n" for x in lines)
        self.send_response(200)
        self.send_header("Content-Type", "application/x-ndjson")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)


def check(name: str, ok: bool, detail: str = "") -> None:
    global FAILS
    print(("PASS " if ok else "FAIL ") + name + ("" if ok or not detail else f"  ({detail[:300]})"))
    if not ok:
        FAILS += 1


def wait_http(port: int, path: str, seconds: float = 90) -> bool:
    """Polls until the website answers (next start takes a few seconds)."""
    end = time.time() + seconds
    while time.time() < end:
        try:
            st, _, _ = smoke.Client(port).req("GET", path)
            if st == 200:
                return True
        except OSError:
            pass
        time.sleep(0.5)
    return False


def path_of(location: str) -> str:
    u = urllib.parse.urlparse(location)
    return u.path + ("?" + u.query if u.query else "")


def web_sign_in(web: smoke.Client, home: smoke.Client, email: str, password: str):
    """One browser sign-in: website start -> home sign-in page -> form -> callback on the website.

    Returns (callback status, callback location, callback path) so callers can replay or tamper.
    """
    st, hd, _ = web.req("GET", "/api/auth/account/start")
    loc = hd.get("location", "")
    if st != 302 or "/authorize?" not in loc:
        return st, loc, ""
    q = dict(urllib.parse.parse_qsl(urllib.parse.urlparse(loc).query))
    _, _, page = home.req("GET", path_of(loc))
    m = re.search(rb'name="csrf" value="([^"]+)"', page)
    st, hd, _ = home.form("/authorize", dict(q, csrf=m.group(1).decode() if m else "", email=email, password=password))
    cb = hd.get("location", "")
    if st not in (302, 303) or "/api/auth/account/callback" not in cb:
        return st, cb, ""
    cb_path = path_of(cb)
    st, hd, _ = web.req("GET", cb_path)
    return st, hd.get("location", ""), cb_path


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--no-build", action="store_true", help="reuse the website's existing .next build")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs) for debugging")
    args = ap.parse_args()

    work = tempfile.mkdtemp(prefix="web-acct-e2e-")
    os.chmod(work, 0o700)
    procs: list[subprocess.Popen] = []
    web_proc = None
    model = http.server.ThreadingHTTPServer(("127.0.0.1", 0), StreamingFakeModel)
    threading.Thread(target=model.serve_forever, daemon=True).start()
    try:
        acc_bin, gw_bin = gwe.build(work)
        if not args.no_build:
            r = subprocess.run(["npx", "next", "build"], cwd=WEB, capture_output=True, text=True, timeout=1200)
            check("website builds", r.returncode == 0, r.stdout[-300:] + r.stderr[-300:])
            if r.returncode != 0:
                return FAILS

        a_port, w_port = smoke.free_port(), smoke.free_port()
        issuer = f"http://127.0.0.1:{a_port}"
        web_origin = f"http://127.0.0.1:{w_port}"
        a_admin = secrets.token_urlsafe(32)
        gwe.secret_file(os.path.join(work, "acct-admin.key"), a_admin)
        a_env = {"PATH": os.environ.get("PATH", ""), "ACCOUNTS_LISTEN": f"127.0.0.1:{a_port}", "ACCOUNTS_ISSUER": issuer,
                 "ACCOUNTS_DATA_DIR": os.path.join(work, "acct-data"), "ACCOUNTS_ADMIN_KEY_FILE": os.path.join(work, "acct-admin.key"),
                 "ACCOUNTS_ALLOW_INSECURE_HTTP": "on",
                 # SECURITY-WARNING: loopback http web client, allowed only for 127.0.0.1/::1 with a port (DEV ONLY).
                 "ACCOUNTS_WEB_CLIENTS": f"{CLIENT_ID}={web_origin}/api/auth/account/callback"}
        procs.append(smoke.start(acc_bin, a_env))
        home = smoke.Client(a_port)
        st, keys = home.json("GET", "/v1/keys")
        home_key = keys["keys"][0]["x"] if st == 200 else ""
        check("account service up with the website as a web client", st == 200 and len(home_key) == 43)

        g_port, g_admin, enroll = smoke.free_port(), secrets.token_urlsafe(24), secrets.token_urlsafe(24)
        gwe.secret_file(os.path.join(work, "gw-accounts.key"), secrets.token_urlsafe(32))
        g_env = {"PATH": os.environ.get("PATH", ""), "GATEWAY_LISTEN": f"127.0.0.1:{g_port}", "GATEWAY_ID": GATEWAY_ID,
                 "GATEWAY_ADMIN_KEY": g_admin, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": secrets.token_hex(32),
                 "GATEWAY_ATTACHMENT_DIR": os.path.join(work, "att"), "GATEWAY_WORKSPACE_DIR": os.path.join(work, "ws"),
                 "GATEWAY_ACCOUNTS_ACCEPT": "on", "GATEWAY_ACCOUNTS_HOMES": f"{issuer}|{home_key}",
                 "GATEWAY_ACCOUNTS_KEY_FILE": os.path.join(work, "gw-accounts.key")}
        procs.append(smoke.start(gw_bin, g_env))
        g = smoke.Client(g_port)
        st, out = g.json("POST", "/v1/nodes/register", enroll, {"name": "fake", "kind": "gpu", "vram_gb": 8,
                                                                 "endpoint": f"http://127.0.0.1:{model.server_address[1]}", "models": ["m"]})
        check("gateway up, fake model node registered", st == 201, json.dumps(out))
        st, out = g.json("POST", "/v1/admin/keys", g_admin, {"name": "web-service"})
        web_key = out.get("key", "")

        # ---- the website ----
        w_env = {"PATH": os.environ.get("PATH", ""), "HOME": work, "NODE_NO_WARNINGS": "1",
                 "DB_PATH": os.path.join(work, "web.sqlite"), "COOKIE_SECURE": "false",
                 "ADMIN_EMAIL": "admin@e2e.test", "ADMIN_PASSWORD": "e2e-admin-password-123",
                 "WEB_DATA_KEY": base64.b64encode(secrets.token_bytes(32)).decode(),
                 "GATEWAY_URL": f"http://127.0.0.1:{g_port}", "GATEWAY_API_KEY": web_key, "GATEWAY_PER_USER_KEYS": "false",
                 "ENGINE_MODE": "auto", "SIMULATED_PEERS": "false",
                 "WEB_ACCOUNTS_HOME": issuer, "WEB_ACCOUNTS_CLIENT_ID": CLIENT_ID,
                 "WEB_ACCOUNTS_REDIRECT_URL": f"{web_origin}/api/auth/account/callback", "WEB_ACCOUNTS_GATEWAY_ID": GATEWAY_ID}
        web_log = open(os.path.join(work, "web.log"), "wb")
        web_proc = subprocess.Popen(["npx", "next", "start", "-p", str(w_port), "-H", "127.0.0.1"], cwd=WEB, env=w_env,
                                    stdin=subprocess.DEVNULL, stdout=web_log, stderr=subprocess.STDOUT)
        check("website up", wait_http(w_port, "/api/health"))
        st, out = smoke.Client(w_port).json("GET", "/api/auth/account")
        check("website offers account sign-in, naming the home", st == 200 and out.get("enabled") is True and out.get("host") == f"127.0.0.1:{a_port}", json.dumps(out))

        # ---- a person with a one-time password from the operator ----
        email = "web-e2e@example.org"
        st, out = home.json("POST", "/v1/admin/accounts", a_admin, {"email": email})
        otp = out.get("one_time_password", "")
        web, br = smoke.Client(w_port), smoke.Client(a_port)
        st, loc, _ = web_sign_in(web, br, email, otp)
        check("one-time password not changed yet: website refuses", st == 302 and "account_error=account_password_change" in loc, f"{st} {loc}")

        # The person picks their own password at the home (the way the IDE does it).
        q, csrf, verifier, redirect = gwe.sign_in(home, issuer)
        st, hd, _ = home.form("/authorize", dict(q, csrf=csrf, email=email, password=otp))
        code = urllib.parse.parse_qs(urllib.parse.urlparse(hd.get("location", "")).query).get("code", [""])[0]
        st, _, body = home.form("/token", {"grant_type": "authorization_code", "code": code, "client_id": "p2p-ai-ide",
                                           "redirect_uri": redirect, "code_verifier": verifier, "resource": issuer})
        native = json.loads(body or b"{}")
        password = "web end to end passphrase"
        st, _ = home.json("POST", "/v1/me/password", native.get("access_token", ""), {"current": otp, "new": password})
        check("password changed at the home", st in (200, 204), str(st))

        # ---- sign in on the website ----
        web, br = smoke.Client(w_port), smoke.Client(a_port)
        st, loc, cb_path = web_sign_in(web, br, email, password)
        check("website sign-in creates the user and lands on the welcome page", st == 302 and loc.endswith("/app/welcome"), f"{st} {loc}")
        check("website session cookie set, state cookie cleared", "p2p_session" in web.cookies and "p2p_acct_state" not in web.cookies, str(list(web.cookies)))
        st, hd, _ = web.req("GET", cb_path)
        check("replayed callback refused", st == 302 and "account_error=account_state" in hd.get("location", ""), hd.get("location", ""))

        st, me = web.json("GET", "/api/auth/me")
        check("website knows the person", st == 200 and json.dumps(me).find(email) >= 0, json.dumps(me)[:200])
        csrf_h = {"x-csrf-token": web.cookies.get("p2p_csrf", ""), "Content-Type": "application/json"}
        st, _, body = web.req("POST", "/api/chat", json.dumps({"model": "m", "stream": False, "messages": [{"role": "user", "content": "hi"}]}).encode(), csrf_h)
        check("chat through the gateway with the account's own token", st == 200 and b"fake model" in body, f"{st} {body[:200]!r}")
        st, out = g.json("GET", "/v1/admin/keys", g_admin)
        acct = [k for k in out.get("keys", out.get("data", [])) if str(k.get("name", "")).startswith("acct u_")] if isinstance(out, dict) else []
        check("the gateway counted it on the account's own key, not the website's", len(acct) == 1, json.dumps(out)[:300])

        # Login CSRF: a browser that started its own sign-in must not accept a callback carrying another state.
        other_web = smoke.Client(w_port)
        other_web.req("GET", "/api/auth/account/start")
        st, hd, _ = other_web.req("GET", "/api/auth/account/callback?state=" + "A" * 43 + "&code=abcdefghij")
        check("callback with another browser's state refused", st == 302 and "account_error=account_state" in hd.get("location", ""), hd.get("location", ""))
        check("and it did not sign that browser in", "p2p_session" not in other_web.cookies, str(list(other_web.cookies)))

        # ---- a local password user is not taken over by e-mail ----
        admin = smoke.Client(w_port)
        st, _, _ = admin.req("POST", "/api/auth/login", json.dumps({"email": "admin@e2e.test", "password": "e2e-admin-password-123"}).encode(), {"Content-Type": "application/json"})
        st, out = home.json("POST", "/v1/admin/accounts", a_admin, {"email": "admin@e2e.test"})
        ad_otp = out.get("one_time_password", "")
        q, csrf, verifier, redirect = gwe.sign_in(home, issuer)
        st, hd, _ = home.form("/authorize", dict(q, csrf=csrf, email="admin@e2e.test", password=ad_otp))
        code = urllib.parse.parse_qs(urllib.parse.urlparse(hd.get("location", "")).query).get("code", [""])[0]
        st, _, body = home.form("/token", {"grant_type": "authorization_code", "code": code, "client_id": "p2p-ai-ide",
                                           "redirect_uri": redirect, "code_verifier": verifier, "resource": issuer})
        home.json("POST", "/v1/me/password", json.loads(body or b"{}").get("access_token", ""), {"current": ad_otp, "new": "admin takeover passphrase"})
        st, loc, _ = web_sign_in(smoke.Client(w_port), smoke.Client(a_port), "admin@e2e.test", "admin takeover passphrase")
        check("same e-mail as a local password user: refused, no takeover", st == 302 and "account_error=account_email_taken" in loc, f"{st} {loc}")

        # ---- sign-out revokes at the home ----
        def web_sessions(tok: str) -> list:
            st, out = home.json("GET", "/v1/me/sessions", tok)
            return [s for s in out.get("sessions", []) if s.get("client") == CLIENT_ID] if st == 200 else []

        def native_token() -> str:
            nonlocal native
            st, _, body = home.form("/token", {"grant_type": "refresh_token", "refresh_token": native.get("refresh_token", ""),
                                               "client_id": "p2p-ai-ide", "resource": issuer})
            native = dict(native, **json.loads(body or b"{}"))
            return native.get("access_token", "")

        check("the website holds one session at the home", len(web_sessions(native_token())) == 1)
        st, _, _ = web.req("POST", "/api/auth/logout", b"{}", csrf_h)
        check("website sign-out", st in (200, 204), str(st))
        check("sign-out ended the website's session at the home", len(web_sessions(native_token())) == 0)

        # ---- a session ended at the home ends the website sign-in ----
        # The home allows 20 credential calls a minute per IP and this whole run comes from 127.0.0.1; wait for a
        # fresh window so the refusal below is the ended session, not the rate limit (which the website correctly
        # reports as "busy" and keeps the person signed in).
        time.sleep(61)
        web, br = smoke.Client(w_port), smoke.Client(a_port)
        st, loc, _ = web_sign_in(web, br, email, password)
        check("signed in again to the same user", st == 302 and loc.endswith("/app"), f"{st} {loc}")
        tok = native_token()
        for s in web_sessions(tok):
            home.json("DELETE", f"/v1/me/sessions/{s.get('id')}", tok)
        csrf_h = {"x-csrf-token": web.cookies.get("p2p_csrf", ""), "Content-Type": "application/json"}
        st, _, body = web.req("POST", "/api/chat", json.dumps({"model": "m", "stream": False, "messages": [{"role": "user", "content": "hi"}]}).encode(), csrf_h)
        check("chat after the home ended the session asks to sign in again", st == 401 and b"account_signin_expired" in body, f"{st} {body[:200]!r}")
        st, _ = web.json("GET", "/api/auth/me")
        check("and the website session is gone", st == 401, str(st))
    finally:
        if web_proc is not None:
            web_proc.terminate()
            try:
                web_proc.wait(15)
            except subprocess.TimeoutExpired:
                web_proc.kill()
        for p in procs:
            smoke.stop(p)
        model.shutdown()
        if args.keep:
            print(f"work folder kept: {work}")
        else:
            shutil.rmtree(work, ignore_errors=True)
    print(f"{FAILS} failed")
    return FAILS


if __name__ == "__main__":
    sys.exit(main())
