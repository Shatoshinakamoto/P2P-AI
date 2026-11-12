#!/usr/bin/env python3
"""End-to-end check of the all-in-one volunteer stack in remote mode, against a gateway on this host's LAN address.

Purpose (docs/commands/remote-gateway-e2e.md): setup.sh --gateway-url ... --gateway-on-lan puts the node on internal
networks only and gives it one way out, the gateway relay (docs/features/egress-proxy.md, mode gateway). The cloud
comparison runs tested that on a Linux Docker bridge address; this script tests it the way a volunteer would, on any
host with Docker (Linux Docker Engine or Docker Desktop on Windows with Git Bash):

    1. a throw-away Go gateway, built from this checkout, runs natively with its own test CA: the admin API on
       127.0.0.1 only, the node port (HTTPS) on this host's private LAN address only, approval of new nodes on;
    2. setup.sh refuses the URLs it must refuse (exit 2): a private address without --gateway-on-lan, a loopback
       address, plain http;
    3. setup.sh --gateway-url https://<lan-ip>:<port> --gateway-on-lan --mock-ollama sets up and starts the stack; its
       isolation probes must say probe-backend and probe-relay are isolated;
    4. the node attaches through the relay, is approved, serves the mock model, and one chat reaches it;
    5. the relay's log shows "kind=relay target=<lan-ip>:<port> outcome=ok" with bytes both ways and no other
       target opened (the node is stopped to close its tunnel, then started: it must come back, still approved);
    6. from where the node sits (relay_internal), the relay opens a tunnel to the gateway's node port only: the admin
       port, the host's other ports, loopback, cloud metadata and public sites are refused (403).

Inputs: the checkout; --replace (required: it replaces deploy/volunteer's .env, secrets/ and gateway/, and stops a
running p2p-volunteer stack), --lan-ip, --no-build, --linux, --bash, --setup-timeout, --out, --keep.
Outputs: PASS/FAIL lines and a summary; with --out, redacted logs and summary.json. Exit 0 when every check passed,
1 when a check failed, 2 on a setup error (missing tool, bad option, build or gateway start failed).
Trust boundaries: the gateway listens on 127.0.0.1 (admin API) and on one private LAN address (node port, TLS with a
one-day test certificate, a random enrollment token, approval on); it is stopped in a finally block. Keys and tokens
come from the OS CSPRNG (secrets), are kept in a private temp folder, reach the gateway as environment variables and
setup.sh as files, and are never printed or put on a command line (CWE-214, CWE-532).
Security notes: argument lists only, never a shell string (CWE-78); children get an environment built from scratch
(selftrain_e2e.child_env, CWE-526) except the build tools and setup.sh, which need the caller's Go and Docker settings;
TLS verification stays on against the test CA (CWE-295); saved logs are redacted (LAN address, home and work paths,
any key) before they are written (CWE-532, CWE-200).
Dependencies: Python 3.9+ standard library, the Go toolchain, Docker with Compose 2.24+, bash (Git Bash on Windows),
and the helpers of scripts/selftrain_e2e.py.
"""
from __future__ import annotations

import argparse
import hashlib
import ipaddress
import json
import os
import re
import secrets
import shutil
import socket
import ssl
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from selftrain_e2e import EXE, ROOT, Checks, child_env, free_port, wait_for  # noqa: E402

VOL = ROOT / "deploy" / "volunteer"
MODEL = "mock-model:1b"  # the mock Ollama's model
GATEWAY_ID = "remote-e2e-gw"
NODE_NAME = "remote-e2e-node"
PROJECT = "p2p-volunteer"  # deploy/volunteer/compose.yml `name:`
# The private ranges setup.sh treats as "needs --gateway-on-lan" (RFC 1918 and RFC 6598 shared address space).
PRIVATE_NETS = [ipaddress.ip_network(n) for n in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10")]

# Runs inside the probe container on relay_internal, read from stdin (no quoting through a command line). It asks the
# relay for one CONNECT tunnel per target and prints one JSON line per answer, then a verdict line.
RELAY_PROBE = r'''
import json, socket, sys
def ask(target):
    try:
        s = socket.create_connection(("gateway-relay", 3128), timeout=5)
        s.sendall(("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n" % (target, target)).encode())
        line = s.recv(256).split(b"\r\n")[0].decode("ascii", "replace")
        s.close()
        return int(line.split()[1]) if line.startswith("HTTP/") else -1
    except (OSError, ValueError, IndexError):
        return -1
bad = 0
for want, targets in ((200, sys.argv[1]), (403, sys.argv[2])):
    for t in [x for x in targets.split(",") if x]:
        got = ask(t)
        bad += got != want
        print(json.dumps({"target": t, "want": want, "status": got, "ok": got == want}))
print(json.dumps({"verdict": "refuses_others" if bad == 0 else "WRONG", "failed": bad}))
'''


def lan_ip_ok(ip: str) -> bool:
    """Report whether ip is an IPv4 address in the private ranges setup.sh calls "on your LAN".

    :param ip: dotted IPv4 text. SECURITY: only such an address is used as the listen address of the test gateway's
        node port, so the gateway is never put on a public interface or on every interface (NIST SC-7).
    """
    try:
        a = ipaddress.IPv4Address(ip)
    except ValueError:
        return False
    return any(a in n for n in PRIVATE_NETS)


def detect_lan_ip() -> str:
    """Return the IPv4 address of the interface that holds the default route, or "" when there is none.

    A UDP connect sends no packet; it only asks the routing table which source address it would use. 192.0.2.1 is a
    documentation address (RFC 5737), so nothing real is named.
    """
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
            s.connect(("192.0.2.1", 9))
            return s.getsockname()[0]
    except OSError:
        return ""


def find_bash(given: str) -> str:
    """Return the bash to run setup.sh with: --bash, else Git Bash on Windows, else bash on PATH ("" if none).

    SECURITY: on Windows, C:\\Windows\\System32\\bash.exe is the WSL launcher, which would run setup.sh in another
    machine with another Docker; it is refused so the test runs where the user thinks it runs.
    """
    if given:
        return given if Path(given).is_file() else ""
    if os.name == "nt":
        for p in (Path(os.environ.get("ProgramFiles", r"C:\Program Files")) / "Git" / "bin" / "bash.exe",):
            if p.is_file():
                return str(p)
        b = shutil.which("bash") or ""
        return "" if "system32" in b.lower() else b
    return shutil.which("bash") or ""


def redactor(lan_ip: str, work: Path, words: list[str]):
    """Return a function that removes private details from log text before it is saved.

    Replaced: the LAN address, the work folder, the checkout and the home folder (Windows, slash and Git Bash forms)
    and every key or token of the run.
    SECURITY: CWE-532, CWE-200; HistoryTest rule "no private IPs, usernames in paths or secrets".
    """
    pairs = [(w, "<redacted>") for w in words if w]
    for p, name in ((work, "<work>"), (ROOT, "<repo>"), (Path.home(), "~")):
        pairs += [(str(p), name), (p.as_posix(), name)]
        # Git Bash prints C:\Users\x as /c/Users/x.
        if len(p.drive) == 2 and p.drive[1] == ":":
            pairs.append(("/" + p.drive[0].lower() + p.as_posix()[2:], name))
    pairs.append((lan_ip, "<lan-ip>"))

    def red(text: str) -> str:
        for old, new in pairs:
            if old:
                text = text.replace(old, new)
        return text
    return red


class Api:
    """HTTPS client for the test gateway's admin API on 127.0.0.1, verifying the test CA (CWE-295)."""

    def __init__(self, url: str, ca: Path):
        self.url = url
        self.ctx = ssl.create_default_context(cafile=str(ca))  # SECURITY: verification on, hostname checked

    def call(self, method: str, path: str, key: str, body: dict | None = None, timeout: float = 30.0):
        """Do one request; return (status, parsed JSON or {}). Never raises on HTTP or network errors."""
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(self.url + path, method=method, data=data)
        if body is not None:
            req.add_header("Content-Type", "application/json")
        if key:
            req.add_header("Authorization", "Bearer " + key)
        try:
            with urllib.request.urlopen(req, timeout=timeout, context=self.ctx) as r:  # noqa: S310 - fixed URL
                raw, status = r.read(1 << 20), r.status
        except urllib.error.HTTPError as e:
            raw, status = e.read(1 << 20), e.code
        except (urllib.error.URLError, OSError):
            return 0, {}
        try:
            v = json.loads(raw)
            return status, v if isinstance(v, dict) else {}
        except ValueError:
            return status, {}


def leaf_pin(chain_pem: str) -> str:
    """Return the SHA-256 (hex) of the first certificate in a PEM chain: setup.sh's --pin."""
    first = chain_pem.split("-----END CERTIFICATE-----")[0] + "-----END CERTIFICATE-----\n"
    return hashlib.sha256(ssl.PEM_cert_to_DER_cert(first)).hexdigest()


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--replace", action="store_true",
                    help="required: replace deploy/volunteer's .env, secrets/ and gateway/ (test machines only)")
    ap.add_argument("--lan-ip", default="", help="this host's private LAN address (default: the default route's)")
    ap.add_argument("--no-build", action="store_true", help="pass --no-build to setup.sh (images already built)")
    ap.add_argument("--linux", default="off", choices=("off", "base"), help="setup.sh --linux (default off)")
    ap.add_argument("--bash", default="", help="the bash for setup.sh (default: Git Bash on Windows, else PATH)")
    ap.add_argument("--setup-timeout", type=int, default=2400, help="seconds for setup.sh (60-7200, default 2400)")
    ap.add_argument("--out", type=Path, default=None, help="write redacted logs and summary.json here")
    ap.add_argument("--keep", action="store_true", help="leave the stack running and keep the work folder")
    args = ap.parse_args()
    if not args.replace:
        print("this test replaces deploy/volunteer's setup and stops its stack; run it on a test machine with --replace",
              file=sys.stderr)
        return 2
    if not 60 <= args.setup_timeout <= 7200:
        print("--setup-timeout must be 60-7200", file=sys.stderr)
        return 2
    lan_ip = args.lan_ip or detect_lan_ip()
    if not lan_ip_ok(lan_ip):
        # SECURITY: never guess another interface; the test gateway listens only where the user said (SC-7).
        print("no private LAN address found (10/8, 172.16/12, 192.168/16, 100.64/10); pass --lan-ip", file=sys.stderr)
        return 2
    bash = find_bash(args.bash)
    for tool, ok in (("go", shutil.which("go")), ("docker", shutil.which("docker")), ("bash", bash)):
        if not ok:
            print(f"{tool} is required (see docs/commands/remote-gateway-e2e.md)", file=sys.stderr)
            return 2
    running = subprocess.run(["docker", "compose", "ls", "--format", "json"], capture_output=True, text=True)
    try:
        others = [p.get("Name") for p in json.loads(running.stdout or "[]") if p.get("Name") != PROJECT]
    except ValueError:
        others = []
    if others:
        print(f"note: other Compose projects are running ({', '.join(others)}); one Docker test at a time is the rule")

    work = Path(tempfile.mkdtemp(prefix="remote-gw-e2e-"))  # SECURITY: 0700, unique (CWE-377)
    admin, enroll, signing = (secrets.token_urlsafe(32) for _ in range(3))
    red = redactor(lan_ip, work, [admin, enroll, signing])
    c = Checks()
    gw = None
    gw_log = None
    ran_setup = False  # only a stack this run set up is stopped and its files removed
    saved: dict[str, str] = {}
    results: list[dict] = []

    def check(ok: bool, text: str) -> bool:
        results.append({"ok": bool(ok), "check": red(text)})
        return c.check(ok, red(text))

    def dc(*a: str, timeout: int = 300) -> subprocess.CompletedProcess:
        # The stack's own Compose project, from its folder (it reads the .env setup.sh wrote).
        return subprocess.run(["docker", "compose", *a], cwd=VOL, capture_output=True, text=True, timeout=timeout)

    try:
        # ---- 1. Build the gateway and the certificate tool from this checkout ---------------------------------
        gw_bin, cert_bin = work / ("gateway" + EXE), work / ("gencert" + EXE)
        builds = [(["go", "build", "-trimpath", "-o", str(gw_bin), "./cmd/gateway"], ROOT / "P2P-AI-Gateways" / "Go", {}),
                  # deploy/ingress is a stdlib-only program without a module file, built as in Dockerfile.ingress.
                  (["go", "build", "-trimpath", "-o", str(cert_bin), "main.go", "gencert.go"], ROOT / "deploy" / "ingress",
                   {"GO111MODULE": "off"})]
        for argv, cwd, extra in builds:
            r = subprocess.run(argv, cwd=cwd, env={**os.environ, **extra}, capture_output=True, text=True)
            if r.returncode != 0:
                print("build failed: " + " ".join(argv[:2]) + "\n" + red((r.stdout + r.stderr)[-2000:]), file=sys.stderr)
                return 2

        # ---- 2. Test CA and certificate for 127.0.0.1 and the LAN address (one day) ---------------------------
        tls = work / "tls"
        r = subprocess.run([str(cert_bin), "gencert", "--dir", str(tls), "--names", f"127.0.0.1,{lan_ip}", "--days", "1"],
                           capture_output=True, text=True, env=child_env(work, {}))
        if r.returncode != 0:
            print("gencert failed: " + red(r.stderr[-500:]), file=sys.stderr)
            return 2
        # SECURITY: the CA key is not needed once the certificate exists; nothing can sign with it afterwards.
        (tls / "ca" / "ca.key").unlink(missing_ok=True)
        ca = tls / "ca" / "ca.pem"
        pin = leaf_pin((tls / "server" / "tls.crt").read_text())
        token_file = work / "enroll.token"
        token_file.write_text(enroll)
        token_file.chmod(0o600)

        # ---- 3. Start the gateway: admin API on loopback, node port on the LAN address only --------------------
        api_port = free_port()
        with socket.socket() as s:  # a free port on the LAN address (the node port is not on loopback)
            s.bind((lan_ip, 0))
            node_port = s.getsockname()[1]
        gw_env = child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{api_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
            # SECURITY: one private address, never 0.0.0.0; TLS on; every new node waits for approval (SC-7, AC-3).
            "GATEWAY_NODE_LISTEN": f"{lan_ip}:{node_port}", "GATEWAY_NODE_REQUIRE_APPROVAL": "true",
            "GATEWAY_TLS_CERT": str(tls / "server" / "tls.crt"), "GATEWAY_TLS_KEY": str(tls / "server" / "tls.key"),
            "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"),
            "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            # The stack's node heartbeats every 5 s; a stopped node shows offline after 20 s (step 7).
            "GATEWAY_HEARTBEAT_TIMEOUT_SEC": "20"})
        gw_log = open(work / "gateway.log", "wb")
        gw = subprocess.Popen([str(gw_bin)], cwd=work, env=gw_env, stdin=subprocess.DEVNULL, stdout=gw_log,
                              stderr=subprocess.STDOUT)
        api = Api(f"https://127.0.0.1:{api_port}", ca)
        if not wait_for("gateway health", lambda: api.call("GET", "/health", "")[0] == 200 or gw.poll() is not None, 30) \
                or gw.poll() is not None:
            print("the gateway did not start; see gateway.log (--keep or --out)", file=sys.stderr)
            return 2
        pubf = work / "gateway_public_key_hex"
        pub = wait_for("gateway public key", lambda: pubf.exists() and pubf.read_text().strip(), 10)
        if not pub:
            return 2
        pub_file = work / "pubkey.hex"
        pub_file.write_text(pub + "\n")
        print(f"gateway: up (admin API 127.0.0.1, node port <lan-ip>:{node_port}, approval on)")

        url = f"https://{lan_ip}:{node_port}"
        common = ["--gateway-id", GATEWAY_ID, "--pubkey-file", pub_file.as_posix(), "--token-file", token_file.as_posix(),
                  "--ca-file", ca.as_posix(), "--pin", pin, "--mock-ollama", "--models", MODEL, "--name", NODE_NAME,
                  "--linux", args.linux]
        setup = [bash, (VOL / "setup.sh").as_posix()]

        # ---- 4. setup.sh refuses what it must refuse, before writing anything -------------------------------
        env_file = VOL / ".env"
        before = env_file.stat().st_mtime_ns if env_file.exists() else None
        for name, extra, want in (
                ("a private address without --gateway-on-lan", ["--gateway-url", url], "has a private address"),
                ("a loopback address", ["--gateway-url", f"https://127.0.0.1:{node_port}", "--gateway-on-lan"],
                 "loopback or link-local"),
                ("plain http", ["--gateway-url", f"http://{lan_ip}:{node_port}", "--gateway-on-lan"], "must be https")):
            r = subprocess.run([*setup, "--no-start", "--no-build", *common, *extra], capture_output=True, text=True,
                               timeout=120)
            check(r.returncode == 2 and want in r.stderr, f"setup.sh refuses {name} (exit {r.returncode})")
        after = env_file.stat().st_mtime_ns if env_file.exists() else None
        check(before == after, "setup.sh wrote nothing for the refused URLs")

        # ---- 5. setup.sh in remote mode with --gateway-on-lan ------------------------------------------------
        t0 = time.monotonic()
        ran_setup = True
        argv = [*setup, "--force", *common, "--gateway-url", url, "--gateway-on-lan"] + (["--no-build"] if args.no_build else [])
        try:
            r = subprocess.run(argv, capture_output=True, text=True, timeout=args.setup_timeout)
            out, code = r.stdout + r.stderr, r.returncode
        except subprocess.TimeoutExpired as e:
            out, code = str(e.stdout or "") + str(e.stderr or ""), -1
        saved["setup.log"] = out
        took = time.monotonic() - t0
        if not check(code == 0, f"setup.sh --gateway-url https://<lan-ip>:{node_port} --gateway-on-lan (exit {code}, {took:.0f} s)"):
            print(red(out[-3000:]))
            return 1
        for line, text in (("setup: mode remote", "setup: remote mode"),
                           ("setup: internal networks have no host address", "setup: internal networks have no host address"),
                           ("setup: probe-backend: isolated", "probe-backend: isolated"),
                           ("setup: probe-relay: isolated", "probe-relay: isolated (the relay answers; LAN, host, metadata, internet do not)")):
            check(line in out, text)

        # ---- 6. The node attaches through the relay; approve it; it serves the model; one chat ------------------
        def waiting_node():
            s, body = api.call("GET", "/v1/admin/nodes/attached", admin)
            nodes = [n for n in (body.get("data") or body.get("nodes") or []) if isinstance(n, dict)]
            return next((n for n in nodes if str(n.get("node_name", "")).startswith(NODE_NAME)), None) if s == 200 else None

        n = wait_for("node attached at the gateway", waiting_node, 120, 1)
        check(n is not None, "gateway: the node attached over the relay (TLS, CA and pin checked by the node)")
        if n is None:
            return 1
        check(n.get("approved") is False, "gateway: the new node waits for approval")
        pid = str(n.get("peer_id", ""))
        s, _ = api.call("POST", "/v1/admin/nodes/approve", admin, {"peer_id": pid})
        check(s == 200, f"gateway: the admin approved the node ({s})")

        def model_listed():
            s, body = api.call("GET", "/v1/models", admin)
            return s == 200 and any(isinstance(m, dict) and m.get("id") == MODEL for m in body.get("data") or [])

        check(bool(wait_for("model listed", model_listed, 120, 1)), f"gateway: {MODEL} is listed (the node serves it)")
        s, body = api.call("POST", "/v1/admin/keys", admin, {"name": "remote-e2e", "models": [MODEL], "monthly_token_cap": 100000})
        key, kid = body.get("key") or body.get("secret") or "", body.get("id") or ""
        if key:
            red = redactor(lan_ip, work, [admin, enroll, signing, key])
        s, body = api.call("POST", "/v1/chat/completions", key, {"model": MODEL, "max_tokens": 16,
                                                                "messages": [{"role": "user", "content": "Say hi."}]}, 120)
        choices = body.get("choices") if isinstance(body.get("choices"), list) else []
        content = ((choices[0] if choices and isinstance(choices[0], dict) else {}).get("message") or {}).get("content")
        check(s == 200 and bool(content), f"gateway: a chat went to the node and back ({s})")
        if kid:
            api.call("DELETE", "/v1/admin/keys/" + str(kid), admin)

        # ---- 7. The relay's own log: the node's tunnel, and nothing else ------------------------------------
        # The relay writes one line when a tunnel closes, and the node keeps its connection open, so the node is
        # stopped (its tunnel ends), the line is read, and the node is started again: it must come back through
        # the relay without a new approval (the gateway keeps it by peer id).
        target = f"{lan_ip}:{node_port}"

        def tunnels():
            r = dc("logs", "--no-color", "gateway-relay")
            saved["relay.log"] = r.stdout + r.stderr
            return [ln for ln in saved["relay.log"].splitlines() if "kind=relay" in ln]

        dc("stop", "p2p-node", timeout=120)
        lines = wait_for("relay log line", lambda: [ln for ln in tunnels() if "outcome=ok" in ln], 30, 1) or []
        used = [ln for ln in lines if f"target={target} " in ln and not re.search(r"bytes_up=0 |bytes_down=0 ", ln)]
        check(bool(used), f"relay log: kind=relay target=<lan-ip>:{node_port} outcome=ok, with bytes both ways "
              f"({len(lines)} tunnels)")
        check(all(f"target={target}" in ln for ln in tunnels() if "outcome=ok" in ln), "relay log: no other target was opened")
        check(bool(wait_for("node offline", lambda: not model_listed(), 90, 1)), "gateway: the stopped node went offline")
        dc("start", "p2p-node", timeout=120)
        check(bool(wait_for("model listed again", model_listed, 120, 1)),
              "gateway: the node came back through the relay after a restart, still approved")

        # ---- 8. From relay_internal, the relay opens the gateway's node port only ----------------------------
        refused = ",".join([f"{lan_ip}:{api_port}", f"{lan_ip}:22", f"{lan_ip}:445", f"127.0.0.1:{node_port}",
                            "169.254.169.254:80", "1.1.1.1:443", "example.org:443"])
        r = subprocess.run(["docker", "run", "--rm", "-i", "--network", f"{PROJECT}_relay_internal", "--read-only",
                            "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--entrypoint", "python",
                            os.environ.get("P2P_OLLAMA_GUARD_IMAGE", "p2p-ai/ollama-guard:dev"), "-", target, refused],
                           input=RELAY_PROBE, capture_output=True, text=True, timeout=180)
        saved["relay-probe.jsonl"] = r.stdout + r.stderr
        rows = []
        for ln in r.stdout.splitlines():
            try:
                rows.append(json.loads(ln))
            except ValueError:
                pass
        for row in rows:
            if "target" in row:
                print(red(f"  relay CONNECT {row['target']} -> {row['status']} (want {row['want']})"))
        verdict = (rows[-1] if rows else {}).get("verdict")
        check(verdict == "refuses_others", "relay: tunnel to the gateway's node port only; admin port, host ports, "
              "loopback, metadata and public sites refused")

        for svc in ("p2p-node", "gateway-relay"):
            r = dc("logs", "--no-color", svc)
            saved[f"{svc}.log"] = r.stdout + r.stderr
        print(f"remote-gateway-e2e: {c.passed} passed, {c.failed} failed")
        return 0 if c.failed == 0 and c.passed > 0 else 1
    finally:
        if ran_setup and not args.keep:
            try:
                dc("down", "--remove-orphans", timeout=300)  # volumes stay (a downloaded model is not touched)
            except subprocess.TimeoutExpired:
                print("note: docker compose down timed out; stop the stack in deploy/volunteer by hand")
            # SECURITY: the stack's files name a throw-away token and a gateway that no longer runs (CWE-459).
            for p in (VOL / ".env", VOL / "secrets", VOL / "gateway"):
                if p.is_dir():
                    shutil.rmtree(p, ignore_errors=True)
                elif p.exists():
                    p.unlink()
        if gw is not None and gw.poll() is None:
            gw.terminate()
            try:
                gw.wait(10)
            except subprocess.TimeoutExpired:
                gw.kill()
        if gw_log is not None:
            gw_log.close()
            saved["gateway.log"] = (work / "gateway.log").read_text(errors="replace")
        if args.out is not None:
            args.out.mkdir(parents=True, exist_ok=True)
            for name, text in saved.items():
                (args.out / name).write_text(red(text))
            (args.out / "summary.json").write_text(json.dumps(
                {"passed": c.passed, "failed": c.failed, "checks": results, "linux": args.linux,
                 "no_build": args.no_build, "os": sys.platform}, indent=1) + "\n")
        if args.keep:
            print(f"work folder kept: {work} (the stack still runs, without its gateway; stop it with docker compose down"
                  " in deploy/volunteer)")
        else:
            shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
