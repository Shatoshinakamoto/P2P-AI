#!/usr/bin/env python3
"""volunteer_stack_check.py -- functional checks of a running all-in-one volunteer stack (own gateway).

Purpose: after deploy/volunteer/setup.sh started the stack with its own gateway, prove the whole chain works
through the gateway's public HTTPS API on 127.0.0.1: the node attached and advertises its model, a chat
completion goes gateway -> node -> Ollama (or the test mock) and back, and, with the Linux environment, a
code job runs in the sandbox as its own non-root user with no network. Used by scripts/volunteer_stack_e2e.sh
(docs/commands/volunteer-stack-e2e.md) and by hand on a volunteer's machine.

Inputs and trust boundaries:
  --dir      the deploy/volunteer folder: tls/ca/ca.pem (public CA certificate) and secrets/admin_key (secret,
             read into memory only, never printed or logged, CWE-532)
  --gateway  https://127.0.0.1:8080 by default; only https on a loopback host is accepted, because the admin
             key is sent there (CWE-319, CWE-918)
  --model    the model to ask for; --sandbox to run the code-job checks too
Gateway answers are untrusted: bodies are read with a size cap (CWE-400) and only statuses and short,
expected fields reach the output.
Security: certificate and host-name checks stay on, against the stack's own CA (CWE-295). The throwaway user
key is deleted in a finally block (NIST AC-2).
Exit codes: 0 every check passed, 1 a check failed, 2 bad option or missing file.
Dependencies: Python 3 standard library only.
"""
import argparse
import http.client
import json
import os
import ssl
import sys
import time
import urllib.parse

MAX_BODY = 1 << 20  # SECURITY: cap on any answer body (CWE-400)
RESULTS = []


def why(status, body):
    """Short failure detail: the HTTP status, or the transport error's type when no answer came (status 0).

    Only the exception's class name is shown (for example SSLCertVerificationError), never its message,
    which could carry addresses or paths (CWE-209).
    """
    return status if status else "no answer: " + str(body.get("transport", "unknown"))[:64]


def check(name, ok, detail=""):
    """Record and print one check; detail is a short status string, never a secret."""
    RESULTS.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + ("" if ok else "  [" + str(detail)[:300] + "]"), flush=True)


class Api:
    """HTTPS client for one loopback gateway, verified against the stack's CA."""

    def __init__(self, url, ca):
        u = urllib.parse.urlsplit(url)
        if u.scheme != "https" or u.hostname not in ("127.0.0.1", "localhost") or u.path not in ("", "/"):
            raise ValueError("--gateway must be https://127.0.0.1[:port]")
        self.host, self.port = u.hostname, u.port or 443
        self.ctx = ssl.create_default_context(cafile=ca)  # SECURITY: verification on (CWE-295)

    def call(self, method, path, key, body=None, timeout=120):
        c = http.client.HTTPSConnection(self.host, self.port, timeout=timeout, context=self.ctx)
        try:
            data = None if body is None else json.dumps(body).encode()
            h = {"Authorization": "Bearer " + key}
            if data is not None:
                h["Content-Type"] = "application/json"
            c.request(method, path, body=data, headers=h)
            r = c.getresponse()
            raw = r.read(MAX_BODY)
            try:
                return r.status, json.loads(raw or b"{}")
            except ValueError:
                return r.status, {}
        except OSError as e:
            return 0, {"transport": type(e).__name__}
        finally:
            c.close()


def main():
    ap = argparse.ArgumentParser(description="Functional checks of a running all-in-one volunteer stack.")
    ap.add_argument("--dir", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "deploy", "volunteer"))
    ap.add_argument("--gateway", default="https://127.0.0.1:8080")
    ap.add_argument("--model", required=True)
    ap.add_argument("--sandbox", action="store_true", help="also run code jobs (needs --linux and --dev-tools)")
    ap.add_argument("--wait", type=int, default=120, help="seconds to wait for the node to advertise the model")
    a = ap.parse_args()
    if not a.model or len(a.model) > 128 or not all(ch.isalnum() or ch in "._:-/" for ch in a.model) \
            or not 1 <= a.wait <= 900:
        print("bad --model or --wait", file=sys.stderr)
        return 2
    ca = os.path.join(a.dir, "tls", "ca", "ca.pem")
    try:
        with open(os.path.join(a.dir, "secrets", "admin_key"), encoding="ascii") as f:
            admin = f.read().strip()
        api = Api(a.gateway, ca)
    except (OSError, ValueError) as e:
        print("setup files missing or bad option: " + type(e).__name__, file=sys.stderr)
        return 2

    # 1. The node attached through gw_internal and advertises the model.
    deadline, listed = time.monotonic() + a.wait, False
    while time.monotonic() < deadline and not listed:
        s, body = api.call("GET", "/v1/models", admin)
        listed = s == 200 and any(m.get("id") == a.model for m in body.get("data", []) if isinstance(m, dict))
        if not listed:
            time.sleep(2)
    check("the node attached over the internal network and advertises the model", listed, why(s, body))

    # 2. A user key and a chat completion through gateway -> node -> backend.
    s, body = api.call("POST", "/v1/admin/keys", admin, {"name": "volunteer-check", "models": [a.model],
                                                          "monthly_token_cap": 100000})
    secret, kid = body.get("key") or body.get("secret") or "", body.get("id") or ""
    check("an API key can be created with the admin key", s in (200, 201) and secret and kid, why(s, body))
    try:
        if secret:
            # A node that has just attached can still be warming the model and refuse for capacity; the
            # gateway then answers 503 no_capacity, which a client is meant to retry. Retry like a client
            # would, for at most 60 s, and report the attempts, so a node that never serves still fails.
            deadline, tries = time.monotonic() + 60, 0
            while True:
                tries += 1
                t0 = time.monotonic()
                s, body = api.call("POST", "/v1/chat/completions", secret, {
                    "model": a.model, "max_tokens": 16, "messages": [{"role": "user", "content": "Reply with: ready"}]})
                ms = int((time.monotonic() - t0) * 1000)
                code = (body.get("error") or {}).get("code") if isinstance(body.get("error"), dict) else None
                if s != 503 or code != "no_capacity" or time.monotonic() > deadline:
                    break
                time.sleep(2)
            text = ((body.get("choices") or [{}])[0].get("message") or {}).get("content", "")
            check("a chat completion comes back through the node (%d ms, attempt %d)" % (ms, tries),
                  s == 200 and isinstance(text, str) and text, why(s, body))
    finally:
        if kid:
            s, body = api.call("DELETE", "/v1/admin/keys/" + kid, admin)
            check("the throwaway key is deleted", s in (200, 204), why(s, body))

    # 3. Code jobs in the Linux environment (GATEWAY_EXEC=admin with --dev-tools).
    if a.sandbox:
        def run(steps, wall=30):
            for _ in range(30):  # the runner can need a few seconds to be advertised
                s, body = api.call("POST", "/v1/runs", admin, {"steps": steps, "wall_s": wall})
                if s != 503:
                    return s, body
                time.sleep(2)
            return s, body

        def out(body, i=0):
            steps = (body.get("evidence") or {}).get("steps") or []
            return (steps[i].get("stdout") or "").strip() if i < len(steps) and isinstance(steps[i], dict) else ""

        s, body = run([{"argv": ["python3", "-c", "print(6 * 7)"]}])
        check("a code job runs in the Linux environment", s == 200 and out(body) == "42", why(s, body))
        s, body = run([{"argv": ["id", "-u"]}])
        check("the job runs as the sandbox user, not root", s == 200 and out(body) == "10002", why(s, body))
        probe = ("import socket\nfor t in (('1.1.1.1', 443), ('169.254.169.254', 80), ('host.docker.internal', 22)):\n"
                 "    s = socket.socket(); s.settimeout(2)\n"
                 "    try:\n        s.connect(t); print('reached')\n    except OSError:\n        print('blocked')\n"
                 "    finally:\n        s.close()\n")
        s, body = run([{"argv": ["python3", "-c", probe]}])
        check("the job reaches no network (internet, metadata, host)", s == 200 and out(body).split() == ["blocked"] * 3, why(s, body))

    print("%d/%d checks passed" % (sum(RESULTS), len(RESULTS)))
    return 0 if all(RESULTS) else 1


if __name__ == "__main__":
    sys.exit(main())
