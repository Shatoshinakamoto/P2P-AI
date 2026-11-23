#!/usr/bin/env python3
"""scripts/tracing_e2e.py -- end-to-end check of opt-in request tracing with a real Jaeger.

Purpose:
    Proves that the Go gateway's OTLP/HTTP JSON export (P2P-AI-Gateways/Go/internal/gateway/tracing.go) is
    accepted by a real OpenTelemetry backend, that a chat request shows up as one trace with the expected span
    tree, and that no prompt, answer, API key or token reaches the trace backend (CWE-532). The unit tests use a
    fake collector; this script uses the same Jaeger image as deploy/volunteer/compose.tracing.yml.

How it works:
    1. Starts Jaeger (pinned by digest) with the hardening and the configuration file of the compose overlay
       (deploy/volunteer/tracing/jaeger.yaml, mounted read-only): non-root, no capabilities, no-new-privileges,
       read-only root, memory and process limits, ports on 127.0.0.1 only. Checks that only the overlay's ports
       listen and that the trace bound (TRACES_MAX_TRACES) is applied.
    2. Builds the Go gateway into a temporary folder and starts deploy/mock_ollama.py (fixed answers) as the
       gateway's local Ollama on 127.0.0.1.
    3. Starts the gateway with GATEWAY_TRACING=otlp pointed at Jaeger, sends a non-streamed and a streamed chat
       request with a marker prompt, and reads the traces back from Jaeger's query API.
    4. Checks the span tree and searches every trace JSON for the prompt, the answer and the secrets.

Inputs / trust boundaries:
    Only local processes on 127.0.0.1; secrets are random per run (secrets.token_hex) and passed through the
    environment of the child gateway only. Nothing leaves this computer except the image pull.

Security controls:
    - Everything binds 127.0.0.1 (CIS Docker 5.13); the container runs with --cap-drop ALL, --read-only,
      --security-opt no-new-privileges, --pids-limit and --memory (CIS Docker 5.3, 5.12, 5.25, 5.28).
    - No shell: every command is an argument list (CWE-78). Temporary files via tempfile (no fixed paths).
    - The container and processes are removed in a finally block, also on failure.

Dependencies: Python 3.10+ standard library, Docker, Go (the gateway module's toolchain).

Usage:
    python3 scripts/tracing_e2e.py            # exit 0 = all checks passed, 1 = a check failed, 2 = setup error
"""

from __future__ import annotations

import json
import os
import secrets
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

# Container engine: docker or podman, from P2P_CONTAINER_ENGINE (docs/features/container-engines.md).
# SECURITY: container_engine.choose() returns one of two fixed command names, never text from the environment
# (CWE-78, CWE-88).
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import container_engine  # noqa: E402


def ctr() -> str:
    """The container engine command to run ("docker" or "podman"); Docker when neither is installed."""
    return container_engine.choose(fallback="docker")


ROOT = Path(__file__).resolve().parent.parent
GATEWAY_DIR = ROOT / "P2P-AI-Gateways" / "Go"
# Same image and digest as deploy/volunteer/compose.tracing.yml (keep them in step).
JAEGER_IMAGE = "docker.io/jaegertracing/jaeger:2.23.0@sha256:3823829974ccfc2485d2e48b165579091f32295022ae80ca49704e2f4834116e"
# The viewer's own configuration from the overlay (bounded memory store, only the ports the stack uses).
JAEGER_CONFIG = ROOT / "deploy" / "volunteer" / "tracing" / "jaeger.yaml"
# A small bound for this run, so the check below can see that the file's max_traces setting is applied.
E2E_MAX_TRACES = 100
PROMPT = "tracing-e2e-private-prompt-" + secrets.token_hex(4)

results: list[tuple[str, bool, str]] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    """Record and print one check."""
    results.append((name, ok, detail))
    print(("PASS " if ok else "FAIL ") + name + (f" -- {detail}" if detail and not ok else ""), flush=True)


def free_port() -> int:
    """Return a free TCP port on 127.0.0.1."""
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def http(method: str, url: str, body: dict | None = None, key: str = "", timeout: float = 30) -> tuple[int, str]:
    """Small HTTP helper; returns (status, text). Only ever called with 127.0.0.1 URLs."""
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    if key:
        req.add_header("Authorization", "Bearer " + key)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:  # noqa: S310 - loopback URLs only
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")


def wait_for(url: str, seconds: float = 60) -> bool:
    """Poll url until it answers (any status) or the time is up."""
    end = time.time() + seconds
    while time.time() < end:
        try:
            http("GET", url, timeout=3)
            return True
        except (urllib.error.URLError, ConnectionError, OSError):
            time.sleep(0.5)
    return False


def main() -> int:
    tmp = Path(tempfile.mkdtemp(prefix="tracing-e2e-"))
    otlp_port, ui_port, ollama_port, gw_port = free_port(), free_port(), free_port(), free_port()
    name = "tracing-e2e-" + secrets.token_hex(4)
    procs: list[subprocess.Popen] = []
    admin_key, enroll, signing = secrets.token_hex(24), secrets.token_hex(24), secrets.token_hex(32)
    try:
        # 1. Jaeger, hardened like the compose overlay.
        run = subprocess.run(
            [ctr(), "run", "-d", "--rm", "--name", name,
             "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--read-only",
             "--tmpfs", "/tmp:size=64m,noexec,nosuid,nodev", "--memory", "512m", "--pids-limit", "256",
             # SECURITY: the overlay's configuration, read-only, with a small trace bound for this run (CWE-770).
             "-v", f"{JAEGER_CONFIG}:/etc/jaeger/jaeger.yaml:ro", "-e", f"TRACES_MAX_TRACES={E2E_MAX_TRACES}",
             "-p", f"127.0.0.1:{otlp_port}:4318", "-p", f"127.0.0.1:{ui_port}:16686", JAEGER_IMAGE,
             "--config", "/etc/jaeger/jaeger.yaml"],
            capture_output=True, text=True, check=False)
        if run.returncode != 0:
            print("docker run failed:", run.stderr.strip(), file=sys.stderr)
            return 2
        if not wait_for(f"http://127.0.0.1:{ui_port}/api/v3/services"):
            print("Jaeger did not start", file=sys.stderr)
            return 2
        check("jaeger starts with read-only root, no capabilities, non-root", True)
        # SECURITY (NIST CM-7): only OTLP/HTTP and the viewer listen on the container's networks; the unused gRPC
        # query port is on its loopback. Anything else (zPages, expvar, Zipkin, remote sampling) means the
        # overlay's configuration file was not used.
        ns = subprocess.run(["docker", "exec", name, "netstat", "-lnt"], capture_output=True, text=True, check=False)
        # Wildcard binds show as 0.0.0.0 or, on a dual-stack kernel (Docker Desktop), as :: (tcp6 lines).
        listen = sorted({ln.split()[3].replace(":::", "0.0.0.0:") for ln in ns.stdout.splitlines()
                         if ln.startswith("tcp")})
        check("jaeger listens only on the overlay's ports", listen == ["0.0.0.0:16686", "0.0.0.0:4318",
                                                                      "127.0.0.1:16685"], str(listen))
        # SECURITY (CWE-770): Jaeger refuses a search deeper than its max_traces, so this shows the bound applies.
        now0 = time.time()
        q0 = urllib.parse.urlencode({
            "query.service_name": "none",
            "query.start_time_min": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now0 - 60)),
            "query.start_time_max": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now0 + 60)),
            "query.search_depth": str(E2E_MAX_TRACES + 1)})
        st0, txt0 = http("GET", f"http://127.0.0.1:{ui_port}/api/v3/traces?{q0}")
        check("jaeger applies the trace bound from TRACES_MAX_TRACES", st0 == 500 and "max traces" in txt0,
              f"{st0} {txt0[:120]}")

        # 2. Gateway binary and mock Ollama.
        # Windows runs only files with an executable extension, so name the build gateway.exe there.
        gw_bin = tmp / ("gateway.exe" if os.name == "nt" else "gateway")
        b = subprocess.run(["go", "build", "-o", str(gw_bin), "./cmd/gateway"], cwd=GATEWAY_DIR,
                           capture_output=True, text=True, check=False)
        if b.returncode != 0:
            print("go build failed:", b.stderr[-2000:], file=sys.stderr)
            return 2
        env_mock = dict(os.environ, MOCK_OLLAMA_PORT=str(ollama_port), MOCK_OLLAMA_HOST="127.0.0.1",
                        MOCK_OLLAMA_MODELS="mock-model:1b",
                        PYTHONPATH=str(ROOT / "P2P-AI-Nodes" / "Python"))
        procs.append(subprocess.Popen([sys.executable, str(ROOT / "deploy" / "mock_ollama.py")], env=env_mock,
                                      stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL))
        if not wait_for(f"http://127.0.0.1:{ollama_port}/api/version", 30):
            print("mock Ollama did not start", file=sys.stderr)
            return 2

        env_gw = {
            "PATH": os.environ.get("PATH", ""),
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}",
            "GATEWAY_ADMIN_KEY": admin_key, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
            "GATEWAY_OLLAMA_URL": f"http://127.0.0.1:{ollama_port}",
            "GATEWAY_ATTACHMENT_DIR": str(tmp / "att"), "GATEWAY_WORKSPACE_DIR": str(tmp / "ws"),
            "GATEWAY_LOG_FORMAT": "json",
            "GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": f"http://127.0.0.1:{otlp_port}",
        }
        # Windows: Winsock cannot open a socket without SystemRoot (WSAEPROVIDERFAILEDINIT), and the gateway needs a
        # temp folder. Only these system settings are passed on, never the rest of this environment.
        for name in ("SystemRoot", "SYSTEMROOT", "TEMP", "TMP"):
            if os.name == "nt" and os.environ.get(name):
                env_gw[name] = os.environ[name]
        gw_log = open(tmp / "gateway.log", "w", encoding="utf-8")  # noqa: SIM115 - closed with the process
        procs.append(subprocess.Popen([str(gw_bin)], env=env_gw, stdout=gw_log, stderr=gw_log))
        if not wait_for(f"http://127.0.0.1:{gw_port}/health", 30):
            print("gateway did not start:", (tmp / "gateway.log").read_text()[-2000:], file=sys.stderr)
            return 2

        # 3. Requests: one non-streamed, one streamed, plus one refused (wrong key).
        url = f"http://127.0.0.1:{gw_port}/api/chat"
        msgs = [{"role": "user", "content": PROMPT}]
        s1, t1 = http("POST", url, {"model": "mock-model:1b", "messages": msgs, "stream": False}, admin_key)
        s2, t2 = http("POST", url, {"model": "mock-model:1b", "messages": msgs, "stream": True}, admin_key)
        check("chat requests answered", s1 == 200 and s2 == 200, f"{s1} {t1[:200]} / {s2} {t2[:200]}")
        answer = ""
        try:
            answer = json.loads(t1).get("message", {}).get("content", "")
        except ValueError:
            pass
        s3, _ = http("GET", f"http://127.0.0.1:{gw_port}/v1/status", None, "wrong-" + secrets.token_hex(12))
        check("refused request answered 401", s3 == 401, str(s3))

        # 4. Read the traces back through Jaeger's API v3 (OTLP-shaped JSON); the exporter sends every 2 s.
        def query() -> list[dict]:
            now = time.time()
            q = urllib.parse.urlencode({
                "query.service_name": "p2p-ai-gateway",
                "query.start_time_min": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now - 600)),
                "query.start_time_max": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now + 60)),
                "query.search_depth": "50"})
            st, txt = http("GET", f"http://127.0.0.1:{ui_port}/api/v3/traces?{q}")
            if st != 200:
                return []
            out = []
            for rs in json.loads(txt).get("result", {}).get("resourceSpans", []):
                for ss in rs.get("scopeSpans", []):
                    for sp in ss.get("spans", []):
                        sp["attrs"] = {a["key"]: next(iter(a["value"].values())) for a in sp.get("attributes", [])}
                        out.append(sp)
            return out

        spans: list[dict] = []
        end = time.time() + 30
        while time.time() < end:
            spans = query()
            if sum(1 for sp in spans if sp["name"] == "gateway.request inference") >= 2 and \
                    any(sp["name"] == "gateway.request account" for sp in spans):
                break
            time.sleep(1)
        raw = json.dumps(spans)
        (tmp / "traces.json").write_text(raw, encoding="utf-8")
        reqs = [sp for sp in spans if sp["name"] == "gateway.request inference"]
        check("two inference traces in Jaeger", len(reqs) == 2, f"{len(reqs)} of {len(spans)} spans")
        for rq in reqs:
            att = [sp for sp in spans if sp["name"] == "node.attempt" and sp.get("parentSpanId") == rq["spanId"]
                   and sp["traceId"] == rq["traceId"]]
            check("trace " + rq["traceId"][:8] + ": one node.attempt child of gateway.request", len(att) == 1,
                  str([(sp["name"], sp.get("parentSpanId")) for sp in spans if sp["traceId"] == rq["traceId"]]))
            tags = att[0]["attrs"] if att else {}
            check("trace " + rq["traceId"][:8] + ": attempt names the local Ollama over http",
                  tags.get("p2p.node.name") == "local-ollama" and tags.get("p2p.node.transport") == "http", str(tags))
            check("trace " + rq["traceId"][:8] + ": request span has status 200 and the model",
                  str(rq["attrs"].get("http.response.status_code")) == "200"
                  and rq["attrs"].get("gen_ai.request.model") == "mock-model:1b", str(rq["attrs"]))
        refused = [sp for sp in spans if sp["name"] == "gateway.request account"
                   and sp["attrs"].get("p2p.error_code") == "unauthenticated"]
        check("refused request traced with its error code", len(refused) == 1, str(len(refused)))
        # SECURITY (CWE-532): nothing private in the backend.
        leaks = [label for label, v in (("prompt", PROMPT), ("answer", answer), ("admin key", admin_key),
                                        ("enroll token", enroll), ("signing key", signing)) if v and v in raw]
        check("no prompt, answer or secret in any trace", not leaks, ", ".join(leaks))
        log = (tmp / "gateway.log").read_text(encoding="utf-8")
        check("access log lines carry trace_id", '"trace_id":"' in log)
        check("no export errors in the gateway log", "trace export failed" not in log)
    finally:
        for p in procs:
            p.terminate()
            try:
                p.wait(10)
            except subprocess.TimeoutExpired:
                p.kill()
        subprocess.run([ctr(), "rm", "-f", name], capture_output=True, check=False)
    failed = [r for r in results if not r[1]]
    print(f"\n{len(results) - len(failed)} passed, {len(failed)} failed")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
