#!/usr/bin/env python3
"""End-to-end check: a federation hub carries universal accounts to a member gateway (ADR-030 phase A2b).

Purpose: builds cmd/p2p-accounts and cmd/gateway and starts, on 127.0.0.1 only, an account service
(hub API on, ACCOUNTS_AUDIENCES=hub), a federation hub beside it (HTTPS with the repository's
self-signed test certificate) and a member gateway that has NO GATEWAY_ACCOUNTS_HOMES. It checks that
the hub announces the home to the member, that the home only issues tokens for gateways the hub lists,
that a sign-in works at the member and at the hub, and that disabling the account stops the same
unexpired tokens within seconds. Each check prints PASS or FAIL; the exit code is the number of
failures. Docs: docs/commands/hub-accounts-e2e.md.

Inputs: none from the network; everything runs on 127.0.0.1.
Outputs: PASS/FAIL lines with the measured revocation delay; a temporary folder, deleted at the end.
Security notes:
  - SECURITY-WARNING: the account service and the member run plain HTTP on 127.0.0.1, and the hub
    uses a self-signed test certificate (INSECURE — DEV ONLY).
  - Every secret (admin keys, enrollment and hub keys, account keys) is random per run and reaches
    the services through the child's environment or a 0600 file only, never argv or output (CWE-214,
    CWE-532).
Dependencies: Go toolchain (the go.mod toolchain, Go 1.27.4), Python 3.10+; reuses
scripts/account_service_smoke.py and scripts/gateway_accounts_e2e.py.
"""
from __future__ import annotations

import http.client
import http.server
import json
import os
import secrets
import shutil
import ssl
import sys
import tempfile
import threading
import time
import urllib.parse

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import account_service_smoke as smoke  # noqa: E402
import gateway_accounts_e2e as gwe  # noqa: E402  (build, secret_file, sign_in, FakeModel, check)

# TLS test pair, moved from the retired Rust gateway by ADR-031.
FIXTURES = os.path.join(smoke.REPO, "decentralized", "gateway-core", "tests", "fixtures")
CERT, KEY = os.path.join(FIXTURES, "tls-test-cert.pem"), os.path.join(FIXTURES, "tls-test-key.pem")
HUB_ID, MEMBER_ID = "hub-accounts-e2e", "gw-member-e2e"


class TLSClient(smoke.Client):
    """smoke.Client over HTTPS, trusting only the test certificate (verification stays on)."""

    def req(self, method, path, body=None, headers=None):
        ctx = ssl.create_default_context(cafile=CERT)  # SECURITY: verify against the pinned test CA
        c = http.client.HTTPSConnection("127.0.0.1", self.port, timeout=10, context=ctx)
        c.request(method, path, body=body, headers=dict(headers or {}))
        r = c.getresponse()
        data = r.read()
        c.close()
        return r.status, dict((k.lower(), v) for k, v in r.getheaders()), data


def wait_for(fn, timeout: float = 60.0, step: float = 0.5):
    """Calls fn until it returns a truthy value or timeout seconds pass; returns the last value."""
    end = time.time() + timeout
    v = fn()
    while not v and time.time() < end:
        time.sleep(step)
        v = fn()
    return v


def main() -> int:
    work = tempfile.mkdtemp(prefix="hub-acct-e2e-")
    os.chmod(work, 0o700)
    procs = []
    model = http.server.ThreadingHTTPServer(("127.0.0.1", 0), gwe.FakeModel)
    threading.Thread(target=model.serve_forever, daemon=True).start()
    path = lambda n: os.path.join(work, n)  # noqa: E731
    try:
        acc_bin, gw_bin = gwe.build(work)
        base = {"PATH": os.environ.get("PATH", "")}
        # ---- account service with the hub API ----
        a_port = smoke.free_port()
        issuer = f"http://127.0.0.1:{a_port}"
        a_admin, hub_key = secrets.token_urlsafe(32), secrets.token_urlsafe(32)
        gwe.secret_file(path("acct-admin.key"), a_admin)
        gwe.secret_file(path("acct-hub.key"), hub_key)
        procs.append(smoke.start(acc_bin, dict(base, ACCOUNTS_LISTEN=f"127.0.0.1:{a_port}", ACCOUNTS_ISSUER=issuer,
                                               ACCOUNTS_DATA_DIR=path("acct-data"), ACCOUNTS_ADMIN_KEY_FILE=path("acct-admin.key"),
                                               ACCOUNTS_ALLOW_INSECURE_HTTP="on", ACCOUNTS_HUB_KEY_FILE=path("acct-hub.key"),
                                               ACCOUNTS_AUDIENCES="hub")))
        c = smoke.Client(a_port)
        st, keys = c.json("GET", "/v1/keys")
        home_key = keys["keys"][0]["x"] if st == 200 else ""
        gwe.check("account service up with the hub API", st == 200 and len(home_key) == 43)

        # ---- the hub, beside it ----
        h_port, h_fed = smoke.free_port(), smoke.free_port()
        h_admin = secrets.token_urlsafe(24)
        gwe.secret_file(path("hub-gw-accounts.key"), secrets.token_urlsafe(32))
        gwe.secret_file(path("hub-acct-hub.key"), hub_key)
        procs.append(smoke.start(gw_bin, dict(base, GATEWAY_LISTEN=f"127.0.0.1:{h_port}", GATEWAY_ID=HUB_ID,
                                              GATEWAY_ADMIN_KEY=h_admin, GATEWAY_ENROLL_TOKEN=secrets.token_urlsafe(24),
                                              GATEWAY_SIGNING_KEY=secrets.token_hex(32), GATEWAY_TLS_CERT=CERT, GATEWAY_TLS_KEY=KEY,
                                              GATEWAY_ATTACHMENT_DIR=path("h-att"), GATEWAY_WORKSPACE_DIR=path("h-ws"),
                                              GATEWAY_FEDERATION_HUB="on", GATEWAY_FEDERATION_HUB_LISTEN=f"127.0.0.1:{h_fed}",
                                              GATEWAY_FEDERATION_HUB_KEY_FILE=path("hub-cmd.key"),
                                              GATEWAY_FEDERATION_HUB_PUBKEY_FILE=path("hub-cmd.pub"),
                                              GATEWAY_FEDERATION_HUB_MEMBERS_FILE=path("hub-members.json"),
                                              GATEWAY_FEDERATION_HUB_ACCOUNTS_HOME=f"{issuer}|{home_key}",
                                              GATEWAY_FEDERATION_HUB_ACCOUNTS_KEY_FILE=path("hub-acct-hub.key"),
                                              GATEWAY_ACCOUNTS_ACCEPT="on", GATEWAY_ACCOUNTS_KEY_FILE=path("hub-gw-accounts.key"))))
        h = TLSClient(h_port)
        st, out = h.json("POST", "/v1/admin/federation/tokens", h_admin, {"label": "e2e member"})
        enroll = out.get("token", "")
        gwe.check("hub up, member enrollment token issued", st == 201 and enroll.startswith("p2pfed_"), str(st))
        gwe.secret_file(path("member-fed.token"), enroll)
        hub_pub = open(path("hub-cmd.pub"), encoding="ascii").read().strip()

        # ---- the member: accounts on, no GATEWAY_ACCOUNTS_HOMES ----
        m_port, m_admin, m_enroll = smoke.free_port(), secrets.token_urlsafe(24), secrets.token_urlsafe(24)
        gwe.secret_file(path("member-accounts.key"), secrets.token_urlsafe(32))
        procs.append(smoke.start(gw_bin, dict(base, GATEWAY_LISTEN=f"127.0.0.1:{m_port}", GATEWAY_ID=MEMBER_ID,
                                              GATEWAY_ADMIN_KEY=m_admin, GATEWAY_ENROLL_TOKEN=m_enroll,
                                              GATEWAY_SIGNING_KEY=secrets.token_hex(32),
                                              GATEWAY_ATTACHMENT_DIR=path("m-att"), GATEWAY_WORKSPACE_DIR=path("m-ws"),
                                              GATEWAY_FEDERATION="on", GATEWAY_FEDERATION_URL=f"https://127.0.0.1:{h_fed}",
                                              GATEWAY_FEDERATION_HUB_KEYS=hub_pub, GATEWAY_FEDERATION_TOKEN_FILE=path("member-fed.token"),
                                              GATEWAY_FEDERATION_KEY_FILE=path("member-fed.key"), GATEWAY_FEDERATION_CA_FILE=CERT,
                                              GATEWAY_ACCOUNTS_ACCEPT="on", GATEWAY_ACCOUNTS_KEY_FILE=path("member-accounts.key"))))
        m = smoke.Client(m_port)
        st, _ = m.json("POST", "/v1/nodes/register", m_enroll, {"name": "fake", "kind": "gpu", "vram_gb": 8,
                                                                 "endpoint": f"http://127.0.0.1:{model.server_address[1]}", "models": ["m"]})
        gwe.check("member up with no GATEWAY_ACCOUNTS_HOMES, fake node registered", st == 201, str(st))

        def member_row():
            st, out = h.json("GET", "/v1/admin/federation/members", h_admin)
            rows = out.get("members", []) if st == 200 else []
            return rows[0] if rows else None
        row = wait_for(member_row, 30)
        gwe.check("member joined the hub (pending)", bool(row) and row.get("status") == "pending", json.dumps(row)[:200])
        st, _ = h.json("POST", "/v1/admin/federation/members/approve", h_admin, {"member_id": (row or {}).get("member_id", ""), "trust": "trusted"})
        bound = wait_for(lambda: (member_row() or {}).get("accounts_audience") == MEMBER_ID, 30)
        gwe.check("approved member's account audience bound at the hub", st == 200 and bool(bound))

        # ---- a person signs in at the home ----
        st, out = c.json("POST", "/v1/admin/accounts", a_admin, {"email": "hub-e2e@example.org"})
        acct_id, otp = out.get("account", {}).get("id", ""), out.get("one_time_password", "")
        q, csrf, verifier, redirect = gwe.sign_in(c, issuer)
        st, hd, _ = c.form("/authorize", dict(q, csrf=csrf, email="hub-e2e@example.org", password=otp))
        code = urllib.parse.parse_qs(urllib.parse.urlparse(hd.get("location", "")).query).get("code", [""])[0]
        st, _, body = c.form("/token", {"grant_type": "authorization_code", "code": code, "client_id": "p2p-ai-ide",
                                        "redirect_uri": redirect, "code_verifier": verifier, "resource": issuer})
        tok = json.loads(body or b"{}")
        state = {"rt": tok.get("refresh_token", "")}
        c.json("POST", "/v1/me/password", tok.get("access_token", ""), {"current": otp, "new": "hub end to end passphrase"})

        def gw_token(resource: str) -> tuple[int, str]:
            st, _, body = c.form("/token", {"grant_type": "refresh_token", "refresh_token": state["rt"],
                                            "client_id": "p2p-ai-ide", "resource": resource})
            o = json.loads(body or b"{}")
            state["rt"] = o.get("refresh_token", state["rt"])
            return st, o.get("access_token", "")

        member_tok = wait_for(lambda: gw_token(MEMBER_ID)[1], 30)
        gwe.check("home issues a token for the gateway the hub listed", bool(member_tok))
        st, _ = gw_token("gw-not-in-this-hub")
        gwe.check("home refuses a token for a gateway the hub does not list", st == 400, str(st))
        ok = wait_for(lambda: m.json("GET", "/v1/models", member_tok)[0] == 200, 30)
        gwe.check("member accepts the sign-in with the home the hub announced", bool(ok))
        st, out = m.json("POST", "/v1/chat/completions", member_tok, {"model": "m", "messages": [{"role": "user", "content": "hi"}]})
        gwe.check("chat at the member with the account token", st == 200 and "fake model" in json.dumps(out), str(st))
        _, hub_tok = gw_token(HUB_ID)
        st, _ = h.json("GET", "/v1/models", hub_tok)
        gwe.check("hub accepts sign-ins from the home beside it", st == 200, str(st))
        st, out = h.json("GET", "/v1/admin/federation/hub", h_admin)
        acct = out.get("accounts", {}) if st == 200 else {}
        gwe.check("hub status shows the account sync, no error, no key", bool(acct.get("last_sync")) and not acct.get("last_error")
                  and hub_key not in json.dumps(out), json.dumps(acct))

        # ---- revocation: disable the account; the same unexpired tokens stop ----
        time.sleep(1.1)  # revocation times are whole seconds; tokens issued in the same second count as revoked
        t0 = time.time()
        st, _ = c.json("POST", f"/v1/admin/accounts/{acct_id}/disable", a_admin)
        off_m = wait_for(lambda: m.json("GET", "/v1/models", member_tok)[0] == 401, 40, 0.25)
        delay = time.time() - t0
        gwe.check(f"member refuses the disabled account's token within seconds ({delay:.1f} s)", st == 200 and bool(off_m) and delay < 20)
        off_h = wait_for(lambda: h.json("GET", "/v1/models", hub_tok)[0] == 401, 20, 0.25)
        gwe.check("hub refuses the disabled account's token", bool(off_h))
    finally:
        for p in procs:
            smoke.stop(p)
        model.shutdown()
        shutil.rmtree(work, ignore_errors=True)
    print(f"{gwe.FAILS} failed")
    return gwe.FAILS


if __name__ == "__main__":
    sys.exit(main())
