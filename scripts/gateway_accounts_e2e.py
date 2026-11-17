#!/usr/bin/env python3
"""End-to-end check: a real Go gateway accepts universal account tokens from a real account service.

Purpose (ADR-030 phase A2a): builds cmd/p2p-accounts and cmd/gateway, starts both on loopback,
signs a person in at the account service the way the IDE does (sign-in page, CSRF, PKCE, token
exchange, password change, refresh for the gateway), then uses the token at the gateway: models,
a chat answered by a small fake model server, usage, and refusals (admin route, other audience,
tampered token, a gateway with accounts off). Each check prints PASS or FAIL; the exit code is the
number of failures. Docs: docs/commands/gateway-accounts-e2e.md.

Inputs: none from the network; everything runs on 127.0.0.1.
Outputs: PASS/FAIL lines; a temporary folder, deleted at the end.
Security notes:
  - SECURITY-WARNING: both services run plain HTTP on 127.0.0.1 only (INSECURE — DEV ONLY).
  - Every secret (admin keys, enrollment token, accounts key) is random per run and goes to the
    services through the environment of the child process only, never argv or output (CWE-214, CWE-532).
Dependencies: Go toolchain (the go.mod toolchain, Go 1.27.4), Python 3.10+; reuses the helpers of
scripts/account_service_smoke.py.
"""
from __future__ import annotations

import hashlib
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
import urllib.parse

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import account_service_smoke as smoke  # noqa: E402  (helpers: Client, b64u, free_port, start, stop)

GO_DIR = smoke.GO_DIR
GATEWAY_ID = "gw-accounts-e2e"
FAILS = 0


def check(name: str, ok: bool, detail: str = "") -> None:
    global FAILS
    print(("PASS " if ok else "FAIL ") + name + ("" if ok or not detail else f"  ({detail[:300]})"))
    if not ok:
        FAILS += 1


class FakeModel(http.server.BaseHTTPRequestHandler):
    """A tiny Ollama-shaped node: /api/tags and /api/chat with a fixed answer."""

    def log_message(self, *a):  # keep the output clean
        pass

    def _send(self, obj: dict) -> None:
        b = json.dumps(obj).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):  # noqa: N802
        self._send({"models": [{"name": "m", "model": "m"}]})

    def do_POST(self):  # noqa: N802
        n = int(self.headers.get("Content-Length") or 0)
        self.rfile.read(min(n, 1 << 20))
        self._send({"model": "m", "message": {"role": "assistant", "content": "hello from the fake model"}, "done": True,
                    "prompt_eval_count": 7, "eval_count": 5})


def build(work: str) -> tuple[str, str]:
    acc, gw = os.path.join(work, "p2p-accounts"), os.path.join(work, "gateway")
    subprocess.run(["go", "build", "-trimpath", "-o", acc, "./cmd/p2p-accounts"], cwd=GO_DIR, check=True)
    subprocess.run(["go", "build", "-trimpath", "-o", gw, "./cmd/gateway"], cwd=GO_DIR, check=True)
    return acc, gw


def secret_file(path: str, value: str) -> None:
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    os.write(fd, (value + "\n").encode())
    os.close(fd)


def sign_in(c: smoke.Client, issuer: str) -> tuple[dict, str, str, str]:
    """Open the sign-in page; returns (query, CSRF value, PKCE verifier, redirect URL)."""
    verifier = smoke.b64u(secrets.token_bytes(48))
    redirect = "http://127.0.0.1:53998/cb"
    q = {"response_type": "code", "client_id": "p2p-ai-ide", "redirect_uri": redirect, "state": "e2e",
         "code_challenge": smoke.b64u(hashlib.sha256(verifier.encode()).digest()), "code_challenge_method": "S256"}
    _, _, page = c.req("GET", "/authorize?" + urllib.parse.urlencode(q))
    m = re.search(rb'name="csrf" value="([^"]+)"', page)
    return q, m.group(1).decode() if m else "", verifier, redirect


def main() -> int:
    work = tempfile.mkdtemp(prefix="gw-acct-e2e-")
    os.chmod(work, 0o700)
    procs = []
    model = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FakeModel)
    threading.Thread(target=model.serve_forever, daemon=True).start()
    try:
        acc_bin, gw_bin = build(work)
        # ---- account service ----
        a_port = smoke.free_port()
        issuer = f"http://127.0.0.1:{a_port}"
        a_admin = secrets.token_urlsafe(32)
        secret_file(os.path.join(work, "acct-admin.key"), a_admin)
        a_env = {"PATH": os.environ.get("PATH", ""), "ACCOUNTS_LISTEN": f"127.0.0.1:{a_port}", "ACCOUNTS_ISSUER": issuer,
                 "ACCOUNTS_DATA_DIR": os.path.join(work, "acct-data"), "ACCOUNTS_ADMIN_KEY_FILE": os.path.join(work, "acct-admin.key"),
                 "ACCOUNTS_ALLOW_INSECURE_HTTP": "on"}
        procs.append(smoke.start(acc_bin, a_env))
        c = smoke.Client(a_port)
        st, keys = c.json("GET", "/v1/keys")
        home_key = keys["keys"][0]["x"] if st == 200 else ""
        check("account service up, key published", st == 200 and len(home_key) == 43)

        # ---- gateway with accounts on ----
        g_port, g_admin, enroll = smoke.free_port(), secrets.token_urlsafe(24), secrets.token_urlsafe(24)
        acct_key = secrets.token_urlsafe(32)
        secret_file(os.path.join(work, "gw-accounts.key"), acct_key)
        g_env = {"PATH": os.environ.get("PATH", ""), "GATEWAY_LISTEN": f"127.0.0.1:{g_port}", "GATEWAY_ID": GATEWAY_ID,
                 "GATEWAY_ADMIN_KEY": g_admin, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": secrets.token_hex(32),
                 "GATEWAY_ATTACHMENT_DIR": os.path.join(work, "att"), "GATEWAY_WORKSPACE_DIR": os.path.join(work, "ws"),
                 "GATEWAY_ACCOUNTS_ACCEPT": "on", "GATEWAY_ACCOUNTS_HOMES": f"{issuer}|{home_key}",
                 "GATEWAY_ACCOUNTS_KEY_FILE": os.path.join(work, "gw-accounts.key")}
        procs.append(smoke.start(gw_bin, g_env))
        g = smoke.Client(g_port)
        st, schema = g.json("GET", "/v1/admin/config/schema", g_admin)
        names = json.dumps(schema)
        check("the three settings are in the gateway's settings schema (desktop app Gateway settings page)",
              st == 200 and all(n in names for n in ("ACCOUNTS_ACCEPT", "ACCOUNTS_HOMES", "ACCOUNTS_KEY")), str(st))
        st, out = g.json("POST", "/v1/nodes/register", enroll, {"name": "fake", "kind": "gpu", "vram_gb": 8,
                                                                 "endpoint": f"http://127.0.0.1:{model.server_address[1]}", "models": ["m"]})
        check("fake model node registered", st == 201, json.dumps(out))

        # ---- a person signs in at the home ----
        st, out = c.json("POST", "/v1/admin/accounts", a_admin, {"email": "e2e@example.org"})
        otp = out.get("one_time_password", "")
        q, csrf, verifier, redirect = sign_in(c, issuer)
        st, hd, _ = c.form("/authorize", dict(q, csrf=csrf, email="e2e@example.org", password=otp))
        code = urllib.parse.parse_qs(urllib.parse.urlparse(hd.get("location", "")).query).get("code", [""])[0]
        st, _, body = c.form("/token", {"grant_type": "authorization_code", "code": code, "client_id": "p2p-ai-ide",
                                        "redirect_uri": redirect, "code_verifier": verifier, "resource": issuer})
        out = json.loads(body or b"{}")
        rt, at = out.get("refresh_token", ""), out.get("access_token", "")
        c.json("POST", "/v1/me/password", at, {"current": otp, "new": "end to end passphrase"})

        def gw_token(resource: str, scope: str = "") -> str:
            nonlocal rt
            f = {"grant_type": "refresh_token", "refresh_token": rt, "client_id": "p2p-ai-ide", "resource": resource}
            if scope:
                f["scope"] = scope
            st, _, body = c.form("/token", f)
            o = json.loads(body or b"{}")
            rt = o.get("refresh_token", rt)
            return o.get("access_token", "")

        tok = gw_token(GATEWAY_ID)
        check("signed in, gateway token issued", tok.count(".") == 2)

        # ---- use it at the gateway ----
        st, out = g.json("GET", "/v1/models", tok)
        check("models with the account token", st == 200 and any(m.get("id") == "m" for m in out.get("data", [])), json.dumps(out))
        st, out = g.json("POST", "/v1/chat/completions", tok, {"model": "m", "messages": [{"role": "user", "content": "hi"}]})
        content = (out.get("choices") or [{}])[0].get("message", {}).get("content", "")
        check("chat with the account token", st == 200 and "fake model" in content, json.dumps(out))
        st, out = g.json("GET", "/v1/usage", tok)
        check("usage counted on the account's own key", st == 200 and "12" in json.dumps(out), json.dumps(out))
        st, out = g.json("GET", "/v1/admin/keys", g_admin)
        acct_keys = [k for k in out.get("keys", out.get("data", [])) if str(k.get("name", "")).startswith("acct u_")] if isinstance(out, dict) else []
        check("one user key for the account, role user", len(acct_keys) == 1 and acct_keys[0].get("role") == "user", json.dumps(out)[:300])
        st, _ = g.json("GET", "/v1/admin/keys", tok)
        check("admin route refuses the account token", st in (401, 403), str(st))
        st, _ = g.json("GET", "/v1/models", tok[:-4] + "AAAA")
        check("tampered token refused", st == 401, str(st))
        other = gw_token("gw-some-other-gateway")
        st, _ = g.json("GET", "/v1/models", other)
        check("token for another gateway refused", st == 401, str(st))
        proj = gw_token(GATEWAY_ID, "projects:read")
        st, _ = g.json("POST", "/v1/chat/completions", proj, {"model": "m", "messages": [{"role": "user", "content": "hi"}]})
        check("chat needs the chat scope", st == 403, str(st))

        # ---- a gateway with accounts off ----
        smoke.stop(procs.pop())
        off_env = {k: v for k, v in g_env.items() if not k.startswith("GATEWAY_ACCOUNTS_")}
        procs.append(smoke.start(gw_bin, off_env))
        st, _ = g.json("GET", "/v1/models", gw_token(GATEWAY_ID))
        check("gateway with accounts off refuses account tokens", st == 401, str(st))
        bad_env = dict(g_env, GATEWAY_ID="gw-1")
        smoke.stop(procs.pop())
        r = subprocess.run([gw_bin], env=bad_env, capture_output=True, text=True, timeout=20)
        check("gateway refuses to start with accounts on and the default GATEWAY_ID", r.returncode != 0 and "GATEWAY_ID" in r.stderr, r.stderr.strip()[-200:])
    finally:
        for p in procs:
            smoke.stop(p)
        model.shutdown()
        shutil.rmtree(work, ignore_errors=True)
    print(f"{FAILS} failed")
    return FAILS


if __name__ == "__main__":
    sys.exit(main())
