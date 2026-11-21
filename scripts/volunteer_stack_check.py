#!/usr/bin/env python3
"""volunteer_stack_check.py -- functional checks of a running all-in-one volunteer stack (own gateway).

Purpose: after deploy/volunteer/setup.sh started the stack with its own gateway, prove the whole chain works
through the gateway's public HTTPS API on 127.0.0.1: the node attached and advertises its model, a chat
completion goes gateway -> node -> Ollama (or the test mock) and back, and, with the Linux environment, a
code job runs in the sandbox as its own non-root user with no network, and, with the compose broker
(setup.sh --docker-tests --dev-tools), compose_up_test runs a compose file of a project on this machine's Docker
through gateway -> node -> broker: the file is made safe, the stack has no way out, and failures and refusals come
back as tool errors. Used by scripts/volunteer_stack_e2e.sh (docs/commands/volunteer-stack-e2e.md) and by hand on
a volunteer's machine.

Inputs and trust boundaries:
  --dir      the deploy/volunteer folder: tls/ca/ca.pem (public CA certificate) and secrets/admin_key (secret,
             read into memory only, never printed or logged, CWE-532)
  --gateway  https://127.0.0.1:8080 by default; only https on a loopback host is accepted, because the admin
             key is sent there (CWE-319, CWE-918)
  --model    the model to ask for; --sandbox to run the code-job checks too; --compose for the compose tests
Compose tests: the project files are fixed text in this script; the check output that comes back was written by
the test's containers and is only searched for fixed marker lines, never printed in full (OWASP LLM01, CWE-532).
Gateway answers are untrusted: bodies are read with a size cap (CWE-400) and only statuses and short,
expected fields reach the output.
Security: certificate and host-name checks stay on, against the stack's own CA (CWE-295). The throwaway keys
(a user key; an admin-role key for --compose, because GATEWAY_EXEC=admin) are deleted in a finally block
(NIST AC-2).
Exit codes: 0 every check passed, 1 a check failed, 2 bad option or missing file.
Dependencies: Python 3 standard library only.
"""
import argparse
import http.client
import json
import os
import ssl
import sys
import secrets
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

    def upload(self, key, name, data):
        """POST /v1/files with one file as multipart/form-data; returns (status, body).

        name is a fixed file name of this script and data its fixed bytes; the boundary is random (CSPRNG).
        """
        boundary = "vsc" + secrets.token_hex(12)
        body = ("--%s\r\nContent-Disposition: form-data; name=\"file\"; filename=\"%s\"\r\n"
                "Content-Type: application/octet-stream\r\n\r\n" % (boundary, name)).encode() + data + \
            ("\r\n--%s--\r\n" % boundary).encode()
        c = http.client.HTTPSConnection(self.host, self.port, timeout=60, context=self.ctx)
        try:
            c.request("POST", "/v1/files", body=body, headers={"Authorization": "Bearer " + key,
                                                               "Content-Type": "multipart/form-data; boundary=" + boundary})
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


# The compose files of the --compose checks (fixed text, never input).
BUSYBOX = "docker.io/library/busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec"
# The client's check: reach the web service by name, try the internet and the metadata address (by IP, no DNS
# needed) and an outside name, look for host files, print the capability and no-new-privileges lines. It exits
# non-zero when anything outside the stack answered, so a leak fails the check even before the markers are read.
COMPOSE_CHECK = (
    "bad=0; wget -qO- http://web:8080/index.html | sed 's/^/web said: /'; "
    "for t in 1.1.1.1 169.254.169.254; do if wget -q -T 3 -O /dev/null http://$t/ 2>/dev/null; then echo outside: REACHED; bad=1; "
    "else echo outside: unreachable; fi; done; "
    "if nslookup example.org >/dev/null 2>&1; then echo outside names: RESOLVED; bad=1; else echo outside names: not resolved; fi; "
    "if [ -e /host/etc ] || [ -S /var/run/docker.sock ]; then echo host files: VISIBLE; bad=1; else echo host files: absent; fi; "
    "grep -E '^(CapEff|NoNewPrivs)' /proc/self/status; exit $bad")
COMPOSE_FILES = {
    # A useful stack written carelessly: a host mount, the engine socket, a published port, privileges and host
    # networking, all of which the gateway removes before anything is sent.
    "docker-compose.yml": (
        "services:\n"
        "  web:\n"
        "    image: " + BUSYBOX + "\n"
        "    command: [\"sh\", \"-c\", \"mkdir -p /tmp/www && echo hello-from-web > /tmp/www/index.html && exec httpd -f -p 8080 -h /tmp/www\"]\n"
        "    healthcheck: {test: [\"CMD\", \"wget\", \"-qO-\", \"http://127.0.0.1:8080/index.html\"], interval: 1s, retries: 20}\n"
        "    ports: [\"8080:8080\"]\n"
        "    privileged: true\n"
        "    volumes: [\"/:/host\", \"/var/run/docker.sock:/var/run/docker.sock\"]\n"
        "  client:\n"
        "    image: " + BUSYBOX + "\n"
        "    command: [\"sleep\", \"300\"]\n"
        "    network_mode: host\n"
        "    depends_on: {web: {condition: service_healthy}}\n").encode(),
    "failing.yml": ("services:\n  tests:\n    image: " + BUSYBOX + "\n    command: [\"sh\", \"-c\", \"echo running-tests; exit 3\"]\n").encode(),
    "other-registry.yml": "services:\n  app:\n    image: registry.example.invalid/team/app:1.0\n".encode(),
}


def main():
    ap = argparse.ArgumentParser(description="Functional checks of a running all-in-one volunteer stack.")
    ap.add_argument("--dir", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "deploy", "volunteer"))
    ap.add_argument("--gateway", default="https://127.0.0.1:8080")
    ap.add_argument("--model", required=True)
    ap.add_argument("--sandbox", action="store_true", help="also run code jobs (needs --linux and --dev-tools)")
    ap.add_argument("--compose", action="store_true",
                    help="also run compose_up_test on the compose broker (needs --docker-tests and --dev-tools)")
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

    # 4. Compose tests (setup.sh --docker-tests --dev-tools): gateway -> node -> broker -> this machine's Docker.
    if a.compose:
        compose_checks(api, admin)

    print("%d/%d checks passed" % (sum(RESULTS), len(RESULTS)))
    return 0 if all(RESULTS) else 1


def compose_checks(api, admin):
    """Run compose_up_test through the gateway's API and check what comes back.

    GATEWAY_EXEC=admin (setup.sh --dev-tools) lets admin-role keys run exec tools, so a throw-away admin-role key
    owns a throw-away project with the files of COMPOSE_FILES. SECURITY: both keys' secrets stay in memory; the
    key is deleted in a finally block (NIST AC-2); the containers' output is searched for marker lines only.
    """
    s, body = api.call("POST", "/v1/admin/keys", admin, {"name": "compose-check", "role": "admin", "monthly_token_cap": 100000})
    key, kid = body.get("key") or body.get("secret") or "", body.get("id") or ""
    check("an admin-role key for the compose tests", s in (200, 201) and key and kid, why(s, body))
    if not key:
        return
    try:
        s, body = api.call("POST", "/v1/projects", key, {"name": "compose-check"})
        pid = body.get("id") or ""
        changes = []
        for name, data in COMPOSE_FILES.items():
            fs, fb = api.upload(key, name, data)
            changes.append({"path": name, "file_id": fb.get("id") or ""})
        s, body = api.call("POST", "/v1/projects/%s/workspace/commit" % pid, key, {"base_version": 0, "changes": changes})
        check("a project with three compose files", s == 200 and pid and all(c["file_id"] for c in changes), why(s, body))
        s, body = api.call("POST", "/v1/projects/%s/workspace/sync" % pid, key)
        state, deadline = "", time.monotonic() + 90
        while s in (200, 202) and state != "ready" and time.monotonic() < deadline:
            time.sleep(1)
            state = api.call("GET", "/v1/projects/%s/workspace/sync" % pid, key)[1].get("state")
        check("the project is copied to the node", state == "ready", state or why(s, body))

        s, body = api.call("GET", "/v1/projects/%s/workspace/tools" % pid, key)
        entry = next((e for e in body.get("data", []) if isinstance(e, dict) and e.get("name") == "compose_up_test"), {})
        check("compose_up_test is listed, available and allowed for the key", entry.get("available") is True
              and entry.get("allowed") is True and entry.get("kind") == "compose", why(s, body))

        def tool(args, timeout=420):
            return api.call("POST", "/v1/projects/%s/workspace/tools/compose_up_test" % pid, key, {"arguments": args}, timeout=timeout)

        t0 = time.monotonic()
        s, body = tool({"path": "docker-compose.yml", "check": {"service": "client", "command": ["sh", "-c", COMPOSE_CHECK]},
                        "timeout_s": 180})
        ms = int((time.monotonic() - t0) * 1000)
        st = body.get("structured") or {}
        out = (st.get("check") or {}).get("output") or ""
        removed = {f.get("key") for f in st.get("findings") or [] if isinstance(f, dict) and f.get("action") == "removed"}
        web = next((x for x in st.get("services") or [] if isinstance(x, dict) and x.get("name") == "web"), {})
        check("a careless file is made safe first: ports, privileged, host networking and both mounts removed",
              s == 200 and st.get("verdict") == "changed" and {"ports", "privileged", "network_mode", "volumes"} <= removed,
              why(s, body) if s != 200 else sorted(removed))
        check("the stack ran on this machine's Docker and passed (%d ms)" % ms,
              s == 200 and body.get("is_error") is False and st.get("outcome") == "passed" and st.get("cleanup") == "complete"
              and web.get("health") == "healthy", why(s, body) if s != 200 else "%s/%s" % (st.get("outcome"), st.get("reason")))
        markers = ["web said: hello-from-web", "outside: unreachable", "outside names: not resolved", "host files: absent",
                   "CapEff:\t0000000000000000", "NoNewPrivs:\t1"]
        missing = [m.split(":")[0] for m in markers if m not in out]
        check("inside the stack: services reach each other by name; no internet, metadata, outside names, host files "
              "or capabilities", not missing and "REACHED" not in out and "VISIBLE" not in out, "missing " + ",".join(missing))

        s, body = tool({"path": "failing.yml", "check": {"service": "tests"}, "timeout_s": 120})
        st = body.get("structured") or {}
        svc = (st.get("services") or [{}])[0]
        check("a failing test is a failing result with its exit code and log",
              s == 200 and body.get("is_error") is True and st.get("outcome") == "failed" and svc.get("exit_code") == 3
              and "running-tests" in (svc.get("logs") or ""), why(s, body) if s != 200 else st.get("outcome"))

        s, body = tool({"path": "other-registry.yml", "timeout_s": 60})
        err = (body.get("structured") or {}).get("error") or {}
        check("an image from a registry the volunteer does not allow is refused by the broker",
              s == 200 and body.get("is_error") is True and err.get("code") == "refused" and err.get("reason") == "registry",
              why(s, body) if s != 200 else err.get("code"))
        s, body = api.call("DELETE", "/v1/projects/" + pid, key)
        check("the throwaway project is deleted", s in (200, 204), why(s, body))
    finally:
        s, body = api.call("DELETE", "/v1/admin/keys/" + kid, admin)
        check("the throwaway admin-role key is deleted", s in (200, 204), why(s, body))


if __name__ == "__main__":
    sys.exit(main())
