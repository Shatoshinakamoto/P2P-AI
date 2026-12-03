#!/usr/bin/env python3
"""Local test run of the P2P-AI master gateway on one machine (ADR-032 phase 3; docs/local-test-run.md).

Purpose: the maintainer asked (2026-11-21) to build and test the master with local runs first and to move to the real
Cloudflare domain later, on another machine. This script starts the whole master layout on loopback, from a P2P-AI
checkout and this repository, and checks what each side sees:

    P2P-AI-Stuns (p2preach stun-serve) --signed register--> master registry --signed /v1/stuns--> apps
    gateway A (GATEWAY_MASTER=on)  --open member link (TLS, test CA)--> master root hub (federation-hub, open)
        node A1 serve_master=true   (runs master work)
        node A2 serve_master=false  (refuses master work; the owner's own work still runs)
    gateway B (GATEWAY_MASTER=off) --nothing-->  (must never reach the master)
    gateway C (GATEWAY_MASTER=on, no member key file) --nothing-->  (dormant)

Checks: the registry lists the Stuns server only after a real STUN probe and refuses a dead one; the list verifies
with the pinned root key and a tampered copy does not; only gateway A becomes a member (open joining, trust public);
B and C never contact the master; master work never runs on A2, runs on A1, and A2 still serves A's own key.

Inputs: --p2p-ai (a P2P-AI checkout with ADR-032 phase 2, default ../P2P-AI next to this repository), --keep.
Outputs: PASS/FAIL lines and a summary; exit 0 when every check passed, 1 when one failed, 2 on a setup error.
Trust boundaries: everything binds 127.0.0.1 on ephemeral ports. Keys, tokens and the test CA are made per run with a
CSPRNG (secrets, openssl, keytool new-key) in a 0700 temp folder and never printed (CWE-532, NIST SC-12).
Security notes: argument lists only, never a shell (CWE-78); children get an environment built from scratch
(selftrain_e2e.child_env, CWE-526); TLS is verified against the run's own test CA, never switched off (NIST SC-8);
REGISTRY_ALLOW_PRIVATE=1 is INSECURE — DEV ONLY and used here only because every address is loopback.
Dependencies: Python standard library; go, node/npm and openssl on PATH; the P2P-AI checkout's test helpers
(scripts/selftrain_e2e.py) and mock Ollama (deploy/mock_ollama.py), test-only code that never ships.
"""
from __future__ import annotations

import argparse
import base64
import json
import os
import shutil
import ssl
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
MASTER = HERE.parent  # master/
MODEL = "mock-model:1b"


def https(url: str, ctx: ssl.SSLContext, method: str = "GET", key: str = "", body: dict | None = None,
          headers: dict | None = None, timeout: float = 30.0):
    """One request to a loopback https or http URL this script built. Returns (status, JSON or None); never raises."""
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, method=method, data=data)
    if body is not None:
        req.add_header("Content-Type", "application/json")
    if key:
        req.add_header("Authorization", "Bearer " + key)
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    try:
        with urllib.request.urlopen(req, timeout=timeout, context=ctx if url.startswith("https:") else None) as r:  # noqa: S310
            raw, status = r.read(1 << 20), r.status
    except urllib.error.HTTPError as e:
        raw, status = e.read(1 << 20), e.code
    except (urllib.error.URLError, OSError):
        return 0, None
    try:
        return status, json.loads(raw)
    except ValueError:
        return status, None


def test_ca(work: Path) -> Path:
    """Make the run's test CA and a hub certificate for 127.0.0.1/localhost. Returns the CA file.

    SECURITY: P-256 keys (NIST SP 800-186), SHA-256 signatures, 2-day validity, keys 0600 in the run folder only.
    """
    tls = work / "tls"
    tls.mkdir(mode=0o700)
    run = lambda *a: subprocess.run(list(a), cwd=tls, check=True, capture_output=True)  # noqa: E731
    run("openssl", "ecparam", "-name", "prime256v1", "-genkey", "-noout", "-out", "ca.key")
    run("openssl", "req", "-x509", "-new", "-key", "ca.key", "-sha256", "-days", "2", "-subj", "/CN=master-local test CA",
        "-addext", "basicConstraints=critical,CA:TRUE", "-addext", "keyUsage=critical,keyCertSign,cRLSign", "-out", "ca.pem")
    run("openssl", "ecparam", "-name", "prime256v1", "-genkey", "-noout", "-out", "hub.key")
    run("openssl", "req", "-new", "-key", "hub.key", "-subj", "/CN=localhost", "-out", "hub.csr")
    (tls / "ext.cnf").write_text("subjectAltName=IP:127.0.0.1,DNS:localhost\nextendedKeyUsage=serverAuth\n"
                                 "basicConstraints=CA:FALSE\nkeyUsage=critical,digitalSignature\n")
    run("openssl", "x509", "-req", "-in", "hub.csr", "-CA", "ca.pem", "-CAkey", "ca.key", "-CAcreateserial", "-sha256",
        "-days", "2", "-extfile", "ext.cnf", "-out", "hub.crt")
    for k in ("ca.key", "hub.key"):
        (tls / k).chmod(0o600)
    return tls / "ca.pem"


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--p2p-ai", type=Path, default=MASTER.parent.parent / "P2P-AI", help="P2P-AI checkout (default %(default)s)")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs, configs) and print its path")
    ap.add_argument("--compose", action="store_true",
                    help="test the running Compose master (deploy/compose.yml + compose.local.yml, --profile stuns, made with "
                         "master-init.sh --local-test) instead of starting the hub, registry and Stuns natively")
    args = ap.parse_args()
    p2p = args.p2p_ai.resolve()
    if not (p2p / "scripts" / "selftrain_e2e.py").is_file() or not (p2p / "P2P-AI-Gateways" / "Go" / "internal" / "gateway" / "master.go").is_file():
        print("--p2p-ai must be a P2P-AI checkout with ADR-032 phase 2 (internal/gateway/master.go)", file=sys.stderr)
        return 2
    for tool in ("go", "node", "npm", "openssl") + (("docker",) if args.compose else ()):
        if shutil.which(tool) is None:
            print(f"{tool} is required on PATH", file=sys.stderr)
            return 2
    sys.path.insert(0, str(p2p / "scripts"))
    from selftrain_e2e import Checks, child_env, free_port, node_command, wait_for  # noqa: E402

    work = Path(tempfile.mkdtemp(prefix="master-local-"))  # SECURITY: 0700, unique
    procs: list[subprocess.Popen] = []
    logs = []
    c = Checks()
    plain = ssl.create_default_context()

    def start(name: str, argv: list[str], env: dict, cwd: Path) -> subprocess.Popen:
        log = open(work / f"{name}.log", "wb")
        logs.append(log)
        p = subprocess.Popen(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
        procs.append(p)
        return p

    deploy = MASTER.parent / "deploy"
    compose = ["docker", "compose", "-f", str(deploy / "compose.yml"), "-f", str(deploy / "compose.local.yml"), "--profile", "stuns"]

    def log_text(name: str) -> str:
        if args.compose and name == "hub":
            return subprocess.run([*compose, "logs", "--no-color", "hub"], capture_output=True, text=True).stdout
        return (work / f"{name}.log").read_text("utf-8", "replace")

    def in_hub(path: str) -> str:
        """Reads a file inside the hub container (as its own user; the host user may not own the secret files)."""
        r = subprocess.run([*compose, "exec", "-T", "hub", "cat", path], capture_output=True, text=True)
        return r.stdout.strip() if r.returncode == 0 else ""

    try:
        # ---- 1. Build: Go gateway, federation hub and p2preach from the checkout; the registry from this repository.
        print("building ...")
        bins = work / "bin"
        builds = [("gateway", "P2P-AI-Gateways/Go", "./cmd/gateway")]
        if not args.compose:
            builds += [("federation-hub", "P2P-AI-Gateways/Go", "./cmd/federation-hub"), ("p2preach", "P2P-AI-Nodes/Go", "./cmd/p2preach")]
        for out, cwd, pkg in builds:
            r = subprocess.run(["go", "build", "-o", str(bins / out), pkg], cwd=p2p / cwd, capture_output=True, text=True)
            if r.returncode != 0:
                print(r.stderr[-2000:], file=sys.stderr)
                return 2
        reg_dir = MASTER / "registry"
        r = subprocess.run([str(MASTER / "scripts" / "sync_protocol.sh"), str(p2p)], capture_output=True, text=True)
        if r.returncode != 0:
            print(r.stdout + r.stderr, file=sys.stderr)
            return 2
        for argv in (["npm", "ci", "--no-audit", "--no-fund"], ["npm", "run", "build"]):
            r = subprocess.run(argv, cwd=reg_dir, capture_output=True, text=True)
            if r.returncode != 0:
                print((r.stdout + r.stderr)[-2000:], file=sys.stderr)
                return 2
        keytool = ["node", str(reg_dir / "dist" / "registry" / "src" / "keytool.js")]

        def kt(*a: str) -> dict:
            out = subprocess.run([*keytool, *a], cwd=work, capture_output=True, text=True, check=True).stdout
            return json.loads(out)

        tok = lambda: base64.b16encode(__import__("secrets").token_bytes(24)).decode().lower()  # noqa: E731
        if args.compose:
            # ---- 2-4 (Compose). The stack master-init.sh --local-test made: origin CA, TEST root, loopback ports.
            envs = dict(l.split("=", 1) for l in (deploy / ".env").read_text().splitlines() if "=" in l and not l.startswith("#"))
            root_pub = envs.get("MASTER_TEST_ROOT_PUBLIC_KEY", "")
            if not root_pub:
                print("deploy/.env has no TEST root key: run deploy/master-init.sh --local-test first", file=sys.stderr)
                return 2
            ca = deploy / "secrets" / "origin-ca.pem"
            ctx = ssl.create_default_context(cafile=str(ca))
            keys = work / "keys"
            keys.mkdir(mode=0o700)
            reg_url = "http://127.0.0.1:18787"
            hub_url, hub_member = "https://127.0.0.1:18080", 18443
            if https(reg_url + "/healthz", plain)[0] != 200 or https(hub_url + "/health", ctx)[0] != 200:
                print("the Compose master is not running: docker compose -f deploy/compose.yml -f deploy/compose.local.yml "
                      "--profile stuns up -d --build", file=sys.stderr)
                return 2
            hub_admin, hub_key = in_hub("/run/secrets/hub_admin_key"), in_hub("/data/hub-command.pub")
            if not hub_admin or not hub_key:
                print("could not read the hub's admin key or command key from the container", file=sys.stderr)
                return 2
            # The Stuns container (public `p2preach stuns`) registers itself; wait for the registry to list it.
            want = [{"host": "stuns", "port": 3478, "operator": "project"}]
            raw = ""

            def listed():
                nonlocal raw
                _st, b = https(reg_url + "/v1/stuns", plain)
                raw = json.dumps(b)
                (work / "stuns.json").write_text(raw)
                v = subprocess.run([*keytool, "verify-list", "stuns_list", root_pub, str(work / "stuns.json")], capture_output=True, text=True)
                return v.returncode == 0 and (json.loads(v.stdout or "{}").get("items") or []) == want

            c.check(bool(wait_for("the Stuns container in the signed list", listed, 60)),
                    "registry (container): the Stuns container registered itself, passed the probe and is in the list that verifies with the TEST root")
            (work / "stuns-tampered.json").write_text(raw.replace('"port": 3478', '"port": 3479'))
            v2 = subprocess.run([*keytool, "verify-list", "stuns_list", root_pub, str(work / "stuns-tampered.json")], capture_output=True, text=True)
            c.check(v2.returncode == 1 and '"bad_sig"' in v2.stdout, "app check: a tampered Stuns list is refused (bad_sig)")
            other_root = kt("new-key", str(keys / "other-root.seed"))["public_key"]
            v3 = subprocess.run([*keytool, "verify-list", "stuns_list", other_root, str(work / "stuns.json")], capture_output=True, text=True)
            c.check(v3.returncode == 1 and '"bad_cert"' in v3.stdout, "app check: a list is refused under any other root key (bad_cert)")
            c.check("master gateway sharing off" in log_text("hub"), "master hub: its own sharing switch is off (it never joins itself)")
        else:
            # ---- 2. Keys and the test CA (the real ceremony: P2P-AI-Private docs/master-gateway.md section 3).
            ca = test_ca(work)
            ctx = ssl.create_default_context(cafile=str(ca))
            keys = work / "keys"
            keys.mkdir(mode=0o700)
            root_pub = kt("new-key", str(keys / "root.seed"))["public_key"]
            online_pub = kt("new-key", str(keys / "online.seed"))["public_key"]
            kt("cert", str(keys / "root.seed"), online_pub, "90", str(keys / "online.cert.json"))
            stuns_pub = kt("new-key", str(keys / "stuns.seed"))["public_key"]

            # ---- 3. P2P-AI-Stuns server and the registry.
            stun_port = free_port()  # a TCP port number that is free; the UDP one with the same number almost always is
            # SECURITY-WARNING: p2preach refuses root (CWE-250). Only when this test itself runs as root (a throwaway CI
            # container) is the test-only override set; on a normal machine it runs as the calling user.
            stun_env = child_env(work, {"P2P_REACH_TEST_ALLOW_ROOT": "1"} if hasattr(os, "geteuid") and os.geteuid() == 0 else {})
            reg_port = free_port()
            reg_url = f"http://127.0.0.1:{reg_port}"
            # SECURITY-WARNING: REGISTRY_ALLOW_PRIVATE=1 (INSECURE — DEV ONLY): every address in this run is loopback.
            start("registry", ["node", str(reg_dir / "dist" / "registry" / "src" / "main.js")], child_env(work, {
                "DIRECTORY_LISTEN": f"127.0.0.1:{reg_port}", "REGISTRY_ONLINE_KEY_FILE": str(keys / "online.seed"),
                "REGISTRY_ONLINE_CERT_FILE": str(keys / "online.cert.json"), "REGISTRY_STUNS_KEYS": stuns_pub,
                "REGISTRY_ALLOW_PRIVATE": "1"}), work)
            if not wait_for("registry", lambda: https(reg_url + "/healthz", plain)[0] == 200, 30):
                return 2

            def register(host: str, port: int, seq: int):
                body = json.loads(subprocess.run([*keytool, "stuns-register", str(keys / "stuns.seed"), host, str(port), str(seq)],
                                                 capture_output=True, text=True, check=True).stdout)
                return https(reg_url + "/v1/stuns/register", plain, "POST", body=body)

            dead = free_port()
            c.check(register("127.0.0.1", dead, 1)[0] == 422, "registry: a Stuns server that does not answer STUN is refused (422)")
            # The packaged P2P-AI-Stuns (public p2preach 0.4.0, ADR-032 phase 4): responder plus its own signed register
            # loop. SECURITY-WARNING: --allow-http (INSECURE — DEV ONLY) because this registry is plain http on loopback.
            start("stuns", [str(bins / "p2preach"), "stuns", "--listen", f"127.0.0.1:{stun_port}", "--public-host", "127.0.0.1",
                            "--public-port", str(stun_port), "--key-file", str(keys / "stuns.seed"), "--registry", reg_url,
                            "--allow-http", "--interval", "60"], stun_env, work)
            _b: dict = {}

            def stuns_listed() -> bool:
                nonlocal _b
                st, _b = https(reg_url + "/v1/stuns", plain)
                (work / "stuns.json").write_text(json.dumps(_b))
                v = subprocess.run([*keytool, "verify-list", "stuns_list", root_pub, str(work / "stuns.json")], capture_output=True, text=True)
                return st == 200 and v.returncode == 0 and bool(json.loads(v.stdout or "{}").get("items"))
            c.check(bool(wait_for("p2preach stuns in the list", stuns_listed, 60)),
                    "registry: p2preach stuns registered itself (Go-signed), answered the STUN probe and was listed")
            raw = json.dumps(_b)
            (work / "stuns.json").write_text(raw)
            v = subprocess.run([*keytool, "verify-list", "stuns_list", root_pub, str(work / "stuns.json")], capture_output=True, text=True)
            items = json.loads(v.stdout or "{}").get("items") or []
            c.check(v.returncode == 0 and items == [{"host": "127.0.0.1", "port": stun_port, "operator": "project"}],
                    "registry: /v1/stuns verifies with the pinned root key and lists exactly that server")
            (work / "stuns-tampered.json").write_text(raw.replace(f'"port": {stun_port}', f'"port": {dead}'))
            v2 = subprocess.run([*keytool, "verify-list", "stuns_list", root_pub, str(work / "stuns-tampered.json")], capture_output=True, text=True)
            c.check(v2.returncode == 1 and '"bad_sig"' in v2.stdout, "app check: a tampered Stuns list is refused (bad_sig)")
            other_root = kt("new-key", str(keys / "other-root.seed"))["public_key"]
            v3 = subprocess.run([*keytool, "verify-list", "stuns_list", other_root, str(work / "stuns.json")], capture_output=True, text=True)
            c.check(v3.returncode == 1 and '"bad_cert"' in v3.stdout, "app check: a list is refused under any other root key (bad_cert)")

            # ---- 4. The master root hub: the Go federation hub, open joining (ADR-032 M3), no Ollama of its own.
            hub_admin = tok()
            hub_api, hub_member = free_port(), free_port()
            start("hub", [str(bins / "federation-hub")], child_env(work, {
                "GATEWAY_LISTEN": f"127.0.0.1:{hub_api}", "GATEWAY_ID": "master-local", "GATEWAY_ADMIN_KEY": hub_admin,
                "GATEWAY_SIGNING_KEY": tok(), "GATEWAY_FEDERATION_HUB": "on", "GATEWAY_FEDERATION_HUB_LISTEN": f"127.0.0.1:{hub_member}",
                "GATEWAY_FEDERATION_HUB_KEY_FILE": str(keys / "hub.key"), "GATEWAY_FEDERATION_HUB_PUBKEY_FILE": str(work / "hub.pub"),
                "GATEWAY_FEDERATION_HUB_MEMBERS_FILE": str(work / "hub-members.json"), "GATEWAY_FEDERATION_HUB_OPEN": "true",
                "GATEWAY_TLS_CERT": str(work / "tls" / "hub.crt"), "GATEWAY_TLS_KEY": str(work / "tls" / "hub.key"),
                "GATEWAY_P2P_ONLY": "true", "GATEWAY_DEFAULT_MIN_TRUST": "public", "GATEWAY_EXEC": "off",
                "GATEWAY_ATTACHMENT_DIR": str(work / "hub-attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "hub-workspaces")}), work)
            hub_url = f"https://127.0.0.1:{hub_api}"
            if not wait_for("hub health", lambda: https(hub_url + "/health", ctx)[0] == 200, 30):
                print(log_text("hub")[-3000:], file=sys.stderr)
                return 2
            hub_key = wait_for("hub public key", lambda: (work / "hub.pub").exists() and (work / "hub.pub").read_text().strip(), 10)
            if not hub_key:
                return 2

        # ---- 5. Member gateways. Every one gets the master address and key; only A may use them.
        mock_port = free_port()
        start("mock-ollama", [sys.executable, str(p2p / "deploy" / "mock_ollama.py")], child_env(work, {
            "PYTHONPATH": str(p2p / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": MODEL, "MOCK_OLLAMA_PORT": str(mock_port),
            "MOCK_OLLAMA_HOST": "127.0.0.1"}), p2p / "deploy")
        if not wait_for("mock Ollama", lambda: https(f"http://127.0.0.1:{mock_port}/api/version", plain)[0] == 200, 20):
            return 2
        gws: dict[str, dict] = {}

        def gateway(name: str, master: str, key_file: bool):
            admin, enroll = tok(), tok()
            api, node_port = free_port(), free_port()
            env = {"GATEWAY_LISTEN": f"127.0.0.1:{api}", "GATEWAY_ID": f"gw-{name}", "GATEWAY_ADMIN_KEY": admin,
                   "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": tok(), "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}",
                   "GATEWAY_NODE_KEY_FILE": str(work / f"gw-{name}-node.key"), "GATEWAY_NODE_PUBKEY_FILE": str(work / f"gw-{name}.pub"),
                   "GATEWAY_NODE_TRUST": "trusted", "GATEWAY_NODE_REQUIRE_APPROVAL": "false", "GATEWAY_EXEC": "off",
                   "GATEWAY_ATTACHMENT_DIR": str(work / f"gw-{name}-att"), "GATEWAY_WORKSPACE_DIR": str(work / f"gw-{name}-ws"),
                   "GATEWAY_MASTER": master, "GATEWAY_MASTER_URL": f"https://127.0.0.1:{hub_member}", "GATEWAY_MASTER_HUB_KEYS": hub_key,
                   "GATEWAY_FEDERATION_CA_FILE": str(ca)}
            if key_file:
                env["GATEWAY_FEDERATION_KEY_FILE"] = str(work / f"gw-{name}-federation.key")
            start(f"gw-{name}", [str(bins / "gateway")], child_env(work, env), work)
            url = f"http://127.0.0.1:{api}"
            if not wait_for(f"gateway {name}", lambda: https(url + "/health", plain)[0] == 200, 30):
                print(log_text(f"gw-{name}")[-3000:], file=sys.stderr)
                raise SystemExit(2)
            pub = wait_for("gateway key", lambda: (work / f"gw-{name}.pub").exists() and (work / f"gw-{name}.pub").read_text().strip(), 10)
            tf = work / f"gw-{name}.enroll"
            tf.write_text(enroll)
            tf.chmod(0o600)
            gws[name] = {"url": url, "admin": admin, "node_port": node_port, "pub": pub, "enroll_file": tf}

        def node(gw: str, name: str, serve_master: bool):
            g = gws[gw]
            status_port = free_port()
            cfg = {"node_name": name, "gateway_url": f"http://127.0.0.1:{g['node_port']}", "gateway_id": f"gw-{gw}",
                   "gateway_public_key_hex": g["pub"], "identity_key_file": str(work / f"{name}.key"),
                   "enroll_token_file": str(g["enroll_file"]), "ollama_url": f"http://127.0.0.1:{mock_port}", "heartbeat_interval_s": 1,
                   "status_listen": f"127.0.0.1:{status_port}", "max_cpu_util_pct": 100, "max_ram_util_pct": 100,
                   "hardware": {"cpu_cores": 4, "ram_gb": 16}, "allowed_models": [MODEL], "auto_load": True,
                   "rate_limit_per_min": 10000, "serve_master": serve_master}
            path = work / f"{name}.json"
            path.write_text(json.dumps(cfg))
            path.chmod(0o600)
            argv, env = node_command("python", work / "unused", work, path)
            start(name, argv, env, work)
            return f"http://127.0.0.1:{status_port}"

        def online(gw: str, names: set[str]) -> bool:
            _, s = https(gws[gw]["url"] + "/v1/status", plain, key=gws[gw]["admin"])
            # The gateway shows a node as "<node_name>-<first 6 hex of its peer id>".
            got = {str(n.get("name", "")).rsplit("-", 1)[0] for n in (s or {}).get("nodes") or []
                   if n.get("online") and MODEL in (n.get("models") or [])}
            return names <= got

        gateway("b", "off", True)    # opted out: must never contact the master
        gateway("c", "on", False)    # sharing on but no member key file: dormant
        gateway("a", "on", True)     # sharing on: joins the master
        node("b", "node-b1", True)
        a2 = node("a", "node-a2", False)
        c.check(bool(wait_for("A2 and B1 online", lambda: online("a", {"node-a2"}) and online("b", {"node-b1"}), 90)),
                "nodes: A2 (serve_master off) and B1 online with the model")

        def members():
            _, m = https(hub_url + "/v1/admin/federation/members", ctx, key=hub_admin)
            return (m or {}).get("members") or []

        def a_connected():
            _, f = https(gws["a"]["url"] + "/v1/admin/federation", plain, key=gws["a"]["admin"])
            return (f or {}).get("state") == "connected" and members()

        c.check(bool(wait_for("A joins the master", a_connected, 60)), "gateway A (sharing on): member link to the master is connected")
        ms = members()
        c.check(len(ms) == 1 and ms[0].get("trust") == "public" and ms[0].get("status") == "approved",
                f"master: exactly one member, approved by open joining at trust public ({[(m.get('member_id', '')[:8], m.get('status'), m.get('trust')) for m in ms]})")
        c.check("master gateway sharing on: joining the master" in log_text("gw-a"), "gateway A log says it is joining the master")
        for name, line in (("b", "master gateway sharing off"), ("c", "dormant: set GATEWAY_FEDERATION_KEY_FILE")):
            st, _f = https(gws[name]["url"] + "/v1/admin/federation", plain, key=gws[name]["admin"])
            c.check(st == 404 and line in log_text(f"gw-{name}"),
                    f"gateway {name.upper()}: no member link (admin federation 404) and the log says '{line}'")

        # ---- 6. Master work: a hub user's request at trust public.
        st, kb = https(hub_url + "/v1/admin/keys", ctx, "POST", key=hub_admin, body={"name": "master-local", "monthly_token_cap": 100000})
        user = (kb or {}).get("key", "")
        if st not in (200, 201) or not user:
            print(f"could not create a hub key ({st})", file=sys.stderr)
            return 2

        def ask(url: str, key: str, cx, n: int) -> list[int]:
            out = []
            for i in range(n):
                s, _r = https(url + "/v1/chat/completions", cx, "POST", key=key, headers={"X-P2P-Trust": "public"},
                              body={"model": MODEL, "stream": False, "messages": [{"role": "user", "content": f"hello {i}"}]})
                out.append(s)
            return out

        def jobs(status_url: str) -> int:
            _, s = https(status_url + "/status", plain)
            cnt = (s or {}).get("counters") or (s or {}).get("executor") or {}
            return int(cnt.get("jobs_ok", 0)) if isinstance(cnt, dict) else 0

        before = jobs(a2)
        only_a2 = ask(hub_url, user, ctx, 2)
        c.check(all(s != 200 for s in only_a2) and jobs(a2) == before,
                f"master work with only A2 (serve_master off): not served ({only_a2}) and A2 ran nothing")
        st, kb = https(gws["a"]["url"] + "/v1/admin/keys", plain, "POST", key=gws["a"]["admin"], body={"name": "owner"})
        own = ask(gws["a"]["url"], (kb or {}).get("key", ""), plain, 1)
        c.check(own == [200] and jobs(a2) == before + 1, f"owner first: A's own key is still served by A2 ({own})")
        a1 = node("a", "node-a1", True)
        c.check(bool(wait_for("A1 online", lambda: online("a", {"node-a1"}), 90)), "node A1 (serve_master on) online")
        # The member reports its capacity to the hub every few seconds; until a report carries A1 the hub answers 503
        # no_capacity (A2 does not count: it does not serve the master). Wait for the first answered request.
        c.check(bool(wait_for("the hub sees A1's capacity", lambda: ask(hub_url, user, ctx, 1) == [200], 90, step=2)),
                "master: after A1 joined, the hub's work is answered")
        a1_before, a2_before = jobs(a1), jobs(a2)
        served = ask(hub_url, user, ctx, 4)
        c.check(served == [200] * 4 and jobs(a1) - a1_before == 4 and jobs(a2) == a2_before,
                f"master work runs on A1 only ({served}; A1 new jobs {jobs(a1) - a1_before}, A2 new jobs {jobs(a2) - a2_before})")

        # ---- 7. After all of it the opted-out and dormant gateways still never reached the master.
        ms = members()
        c.check(len(ms) == 1, f"master: still exactly one member after the run ({len(ms)})")
        hub_log = log_text("hub")
        c.check(all(gws[n]["pub"] not in hub_log for n in ("b", "c")), "master log: no trace of gateways B or C")
        print(f"master-local: {c.passed} passed, {c.failed} failed")
        return 0 if c.failed == 0 and c.passed > 0 else 1
    finally:
        for p in procs:
            if p.poll() is None:
                p.terminate()
        for p in procs:
            try:
                p.wait(10)
            except subprocess.TimeoutExpired:
                p.kill()
        for log in logs:
            log.close()
        if args.keep:
            print(f"work folder kept: {work}")
        else:
            shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
