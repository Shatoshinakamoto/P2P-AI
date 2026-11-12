#!/usr/bin/env python3
"""End-to-end check of the Go client library and the p2pai CLI (docs/commands/client-sdk-e2e.md).

Purpose: the unit tests check the clients against fake gateways; this script builds the real Go gateway, the Go node
and the p2pai CLI (or, with --client typescript, the TypeScript library) from the checkout, starts them with the test-only mock Ollama on loopback **over TLS with a private
CA made for the run**, and drives every CLI command a user would:

    health, models, chat (whole, streamed, JSON), embed, usage, files upload/list/get/download/delete,
    projects create/list/get/delete, and the failure paths (no CA file, wrong key, existing download target).

With --client typescript or --client python the same calls go through that library (P2P-AI-Clients/TypeScript/test/
e2e_driver.ts, P2P-AI-Clients/Python/tests/e2e_driver.py), which prints one JSON line per check.

Inputs: the checkout; --client go|typescript|python; --keep keeps the work folder (logs, config) and prints its path.
Outputs: PASS/FAIL lines and a summary; exit 0 when every check passed, 1 otherwise, 2 on a setup error.
Trust boundaries: loopback only, ephemeral ports; the admin key, enroll token, signing key and the user key are made
per run with a CSPRNG and kept in a 0700 temp folder; the CLI reads the user key from a 0600 file and never gets it
on its command line (CWE-214). No key is printed, and the script checks that none appears in any output or log
(CWE-532).
Security notes: argument lists only, never a shell (CWE-78); children get an environment built from scratch
(selftrain_e2e.child_env, CWE-526); the CA key is made by openssl in the work folder and deleted with it; every child
is terminated in a finally block.
Dependencies: Python standard library, the Go toolchain, the openssl command (to make the run's CA), and the helpers
of scripts/selftrain_e2e.py.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import secrets
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from selftrain_e2e import EXE, ROOT, Checks, build, child_env, free_port, node_command, wait_for  # noqa: E402

MODEL = "mock-chat:1b"
GATEWAY_ID = "client-sdk-e2e"


def make_tls(work: Path) -> tuple[Path, Path, Path]:
    """Make a CA and a gateway leaf for 127.0.0.1 and localhost with openssl. Returns (ca, cert, key) paths.

    SECURITY: P-256 keys, SHA-256 signatures, two days of validity, the leaf limited to serverAuth (NIST SP 800-57,
    SP 800-131A); the key files are created in the 0700 work folder and removed with it.
    """
    tls = work / "tls"
    tls.mkdir(mode=0o700)
    ca_key, ca, key, csr, cert = (tls / n for n in ("ca.key", "ca.pem", "gw.key", "gw.csr", "gw.pem"))
    ext = tls / "ext.cnf"
    ext.write_text("subjectAltName=IP:127.0.0.1,DNS:localhost\nextendedKeyUsage=serverAuth\n"
                   "basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\n")
    for argv in (
        ["openssl", "ecparam", "-name", "prime256v1", "-genkey", "-noout", "-out", str(ca_key)],
        ["openssl", "req", "-x509", "-new", "-key", str(ca_key), "-sha256", "-days", "2", "-subj", "/CN=client-sdk-e2e CA",
         "-addext", "basicConstraints=critical,CA:TRUE", "-addext", "keyUsage=critical,keyCertSign,cRLSign", "-out", str(ca)],
        ["openssl", "ecparam", "-name", "prime256v1", "-genkey", "-noout", "-out", str(key)],
        ["openssl", "req", "-new", "-key", str(key), "-subj", "/CN=localhost", "-out", str(csr)],
        ["openssl", "x509", "-req", "-in", str(csr), "-CA", str(ca), "-CAkey", str(ca_key), "-CAcreateserial",
         "-days", "2", "-sha256", "-extfile", str(ext), "-out", str(cert)],
    ):
        r = subprocess.run(argv, capture_output=True, text=True)
        if r.returncode != 0:
            raise RuntimeError("openssl failed: " + r.stderr[-500:])
    for p in (ca_key, key):
        p.chmod(0o600)
    return ca, cert, key


def https_status(url: str, ca: Path, key: str = "") -> tuple[int, dict | None]:
    """One HTTPS request to the loopback gateway, verified with the run's CA. Returns (status, JSON or None)."""
    import ssl
    import urllib.error
    import urllib.request

    ctx = ssl.create_default_context(cafile=str(ca))  # SECURITY: verification on (CWE-295)
    req = urllib.request.Request(url)
    if key:
        req.add_header("Authorization", "Bearer " + key)
    try:
        with urllib.request.urlopen(req, timeout=5, context=ctx) as r:  # noqa: S310 - loopback URL built here
            return r.status, json.loads(r.read(1 << 20))
    except urllib.error.HTTPError as e:
        return e.code, None
    except (urllib.error.URLError, OSError, ValueError):
        return 0, None


def post_json(url: str, ca: Path, key: str, body: dict) -> tuple[int, dict | None]:
    """POST JSON to the loopback gateway over verified TLS."""
    import ssl
    import urllib.error
    import urllib.request

    ctx = ssl.create_default_context(cafile=str(ca))
    req = urllib.request.Request(url, data=json.dumps(body).encode(), method="POST")
    req.add_header("Content-Type", "application/json")
    req.add_header("Authorization", "Bearer " + key)
    try:
        with urllib.request.urlopen(req, timeout=10, context=ctx) as r:  # noqa: S310
            return r.status, json.loads(r.read(1 << 20))
    except urllib.error.HTTPError as e:
        return e.code, None
    except (urllib.error.URLError, OSError, ValueError):
        return 0, None


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--client", choices=("go", "typescript", "python"), default="go",
                    help="go: the p2pai CLI (Go library); typescript / python: that library through its tests/e2e_driver")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs, config) and print its path")
    args = ap.parse_args()
    for tool in ("go", "openssl") + (("node",) if args.client == "typescript" else ()):
        if shutil.which(tool) is None:
            print(f"the {tool} command is required", file=sys.stderr)
            return 2
    work = Path(tempfile.mkdtemp(prefix="client-sdk-e2e-"))  # SECURITY: 0700, unique
    procs: list[subprocess.Popen] = []
    logs = []
    c = Checks()
    secrets_seen: list[str] = []
    outputs: list[str] = []
    try:
        built = build("go", None, work)
        if built is None:
            return 2
        gw_bin, node_bin = built
        cli_bin = work / ("p2pai" + EXE)
        r = subprocess.run(["go", "build", "-o", str(cli_bin), "./cmd/p2pai"], cwd=ROOT / "P2P-AI-Clients" / "Go",
                           capture_output=True, text=True)
        if r.returncode != 0:
            print(r.stderr[-2000:], file=sys.stderr)
            return 2
        ts_driver = work / "ts-client" / "test" / "e2e_driver.js"
        if args.client == "typescript":
            # Compiled into the work folder with the compiler `npm ci` installed, so nothing is fetched here and the
            # checkout stays clean (same as the TypeScript node in selftrain_e2e.build).
            ts_dir = ROOT / "P2P-AI-Clients" / "TypeScript"
            tsc = ts_dir / "node_modules" / "typescript" / "bin" / "tsc"
            if not tsc.is_file():
                print("--client typescript needs `npm ci` run once in P2P-AI-Clients/TypeScript", file=sys.stderr)
                return 2
            r = subprocess.run(["node", str(tsc), "-p", str(ts_dir), "--outDir", str(work / "ts-client")],
                               cwd=ts_dir, capture_output=True, text=True)
            if r.returncode != 0:
                print((r.stdout + r.stderr)[-2000:], file=sys.stderr)
                return 2
            (work / "ts-client" / "package.json").write_text('{"type": "module"}\n')
        try:
            ca, cert, tls_key = make_tls(work)
        except RuntimeError as e:
            print(e, file=sys.stderr)
            return 2
        admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
        secrets_seen += [admin, enroll, signing]
        gw_port, node_port, ol_port, st_port = free_port(), free_port(), free_port(), free_port()
        token_file = work / "enroll.token"
        token_file.write_text(enroll)
        token_file.chmod(0o600)

        def start(name: str, argv: list[str], env: dict, cwd: Path) -> subprocess.Popen:
            log = open(work / f"{name}.log", "wb")
            logs.append(log)
            p = subprocess.Popen(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
            procs.append(p)
            return p

        ol_env = child_env(work, {"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": MODEL,
                                  "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1"})
        start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")], ol_env, ROOT / "deploy")
        ol_url = f"http://127.0.0.1:{ol_port}"
        if not wait_for("mock Ollama", lambda: _plain_ok(ol_url + "/api/version"), 20):
            return 2
        gw_env = child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing, "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}",
            "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"), "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            "GATEWAY_TLS_CERT": str(cert), "GATEWAY_TLS_KEY": str(tls_key)})
        gw = start("gateway", [str(gw_bin)], gw_env, work)
        gw_url = f"https://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: https_status(gw_url + "/health", ca)[0] == 200 or gw.poll() is not None, 30) \
                or gw.poll() is not None:
            print("the gateway did not start; see gateway.log with --keep", file=sys.stderr)
            return 2
        pub = wait_for("gateway public key file", lambda: (work / "gateway_public_key_hex").exists() and (work / "gateway_public_key_hex").read_text().strip(), 10)
        if not pub:
            return 2
        cfg = {"node_name": "sdk-node", "gateway_url": f"https://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
               "gateway_public_key_hex": pub, "identity_key_file": str(work / "node.key"), "enroll_token_file": str(token_file),
               "tls": {"ca_file": str(ca)}, "ollama_url": ol_url, "heartbeat_interval_s": 1,
               "status_listen": f"127.0.0.1:{st_port}", "max_cpu_util_pct": 100, "max_ram_util_pct": 100,
               "hardware": {"cpu_cores": 4, "ram_gb": 16}, "allowed_models": [MODEL]}
        (work / "node.json").write_text(json.dumps(cfg))
        (work / "node.json").chmod(0o600)
        argv, env = node_command("go", node_bin, work, work / "node.json")
        start("node", argv, env, work)

        def node_online():
            _, st = https_status(gw_url + "/v1/status", ca, admin)
            n = next((n for n in (st or {}).get("nodes") or [] if str(n.get("name", "")).startswith("sdk-node")), None)
            return bool(n and n.get("online") and MODEL in (n.get("models") or []))

        c.check(bool(wait_for("node online with the model", node_online, 40)), "gateway: the node attached over TLS and serves the model")
        st, k = post_json(gw_url + "/v1/admin/keys", ca, admin, {"name": "client-sdk-e2e", "monthly_token_cap": 100000})
        user = (k or {}).get("key", "")
        c.check(st in (200, 201) and bool(user), "gateway: a user key was created")
        if not user:
            return 1
        secrets_seen.append(user)
        key_file = work / "user.key"
        key_file.write_text(user + "\n")
        key_file.chmod(0o600)

        base_env = {"P2P_AI_URL": gw_url, "P2P_AI_KEY_FILE": str(key_file), "P2P_AI_CA_FILE": str(ca), "P2P_AI_MODEL": MODEL}

        def cli(*argv: str, env: dict | None = None, stdin: str = "") -> tuple[int, str, str]:
            e = child_env(work, base_env if env is None else env)
            p = subprocess.run([str(cli_bin), *argv], env=e, input=stdin, capture_output=True, text=True, timeout=120)
            outputs.append(p.stdout + p.stderr)
            return p.returncode, p.stdout, p.stderr

        prompt_text = "from stdin"
        if args.client == "go":
            rc, out, _ = cli("health")
            c.check(rc == 0 and out.strip() == "ok, 1 node(s) online", f"p2pai health over TLS ({out.strip()!r})")
            rc, out, _ = cli("models")
            c.check(rc == 0 and MODEL in out.split(), "p2pai models lists the node's model")
            rc, out, _ = cli("chat", "say", "hi")
            c.check(rc == 0 and out.strip() == "hi there", f"p2pai chat: the node's answer ({out.strip()!r})")
            rc, out, _ = cli("chat", "--stream", stdin="from stdin")
            c.check(rc == 0 and out.strip() == "hi there", f"p2pai chat --stream, prompt on stdin ({out.strip()!r})")
            rc, out, _ = cli("--json", "chat", "-s", "be brief", "q")
            try:
                usage = json.loads(out).get("usage") or {}
            except ValueError:
                usage = {}
            c.check(rc == 0 and usage.get("total_tokens", 0) > 0, "p2pai --json chat: the answer has token usage")
            rc, out, err = cli("embed", "-m", MODEL, "abcd", "ab")
            lines = [json.loads(x) for x in out.splitlines() if x.strip()] if rc == 0 else []
            c.check(rc == 0 and len(lines) == 2 and lines[0][:3] == [4.0, 0.5, -1.0],
                    f"p2pai embed: one vector per text from the node's backend ({err.strip()[:120]!r})")
            rc, out, _ = cli("usage")
            c.check(rc == 0 and "requests" in out and "cap 100000" in out, f"p2pai usage ({out.strip()!r})")

            src = work / "notes.txt"
            content = b"client sdk e2e " + secrets.token_hex(8).encode()
            src.write_bytes(content)
            rc, out, err = cli("files", "upload", str(src))
            fid = out.strip()
            c.check(rc == 0 and len(fid) == 32, f"p2pai files upload ({err.strip()[:120]!r})")
            rc, out, _ = cli("files", "list")
            c.check(rc == 0 and fid in out and "notes.txt" in out, "p2pai files list shows the upload")
            rc, out, _ = cli("files", "get", fid)
            try:
                rec = json.loads(out)
            except ValueError:
                rec = {}
            c.check(rc == 0 and rec.get("sha256") == hashlib.sha256(content).hexdigest(), "p2pai files get: the gateway's SHA-256 matches")
            dst = work / "downloaded.txt"
            rc, _, err = cli("files", "download", fid, "-o", str(dst))
            # SECURITY: the CLI creates downloads 0600 (CWE-276). NTFS has no POSIX mode bits (Python reports 0o666
            # there), so the mode is checked off Windows only; the bytes are always checked.
            mode_ok = os.name == "nt" or (dst.stat().st_mode & 0o077) == 0
            c.check(rc == 0 and dst.read_bytes() == content and mode_ok,
                    f"p2pai files download: same bytes, a new file (0600 checked off Windows) ({err.strip()[:120]!r})")
            rc, _, err = cli("files", "download", fid, "-o", str(dst))
            c.check(rc == 2 and "exists" in err, "p2pai files download refuses an existing file")
            rc, _, _ = cli("files", "delete", fid)
            rc2, _, err = cli("files", "get", fid)
            c.check(rc == 0 and rc2 == 1 and "404" in err, "p2pai files delete; the file is gone (404)")

            rc, out, err = cli("projects", "create", "sdk-demo", "--description", "made by client_sdk_e2e")
            pid = out.strip()
            c.check(rc == 0 and len(pid) == 32, f"p2pai projects create ({err.strip()[:120]!r})")
            rc, out, _ = cli("projects", "list")
            c.check(rc == 0 and f"{pid}\towner\tsdk-demo" in out, "p2pai projects list: the key owns the project")
            rc, out, _ = cli("projects", "get", pid)
            c.check(rc == 0 and '"name": "sdk-demo"' in out, "p2pai projects get")
            rc, _, _ = cli("projects", "delete", pid)
            rc2, out, _ = cli("projects", "list")
            c.check(rc == 0 and rc2 == 0 and pid not in out, "p2pai projects delete")

            # Failure paths.
            no_ca = {k2: v for k2, v in base_env.items() if k2 != "P2P_AI_CA_FILE"}
            rc, _, err = cli("health", env=no_ca)
            c.check(rc == 1 and "certificate" in err, "without the CA file the gateway's certificate is refused (CWE-295)")
            wrong = work / "wrong.key"
            wrong.write_text("p2p-" + secrets.token_hex(20))
            wrong.chmod(0o600)
            rc, _, err = cli("usage", env={**base_env, "P2P_AI_KEY_FILE": str(wrong)})
            c.check(rc == 1 and "401" in err, "a wrong key is refused with 401")
            rc, _, err = cli("--key", user, "health")
            c.check(rc == 2, "there is no --key flag (CWE-214)")
            rc, _, err = cli("files", "get", "../admin")
            c.check(rc == 1 and "invalid id" in err, "an id with a path is refused before any request")

        else:
            # The TypeScript or Python client: the driver prints one JSON line per check
            # (P2P-AI-Clients/TypeScript/test/e2e_driver.ts, P2P-AI-Clients/Python/tests/e2e_driver.py).
            # SECURITY: python -I ignores PYTHON* variables and the user site; the driver adds only its own package.
            argv = (["node", str(ts_driver)] if args.client == "typescript" else
                    [sys.executable, "-I", str(ROOT / "P2P-AI-Clients" / "Python" / "tests" / "e2e_driver.py")])
            p = subprocess.run(argv, env=child_env(work, base_env), capture_output=True, text=True, timeout=300)
            outputs.append(p.stdout + p.stderr)
            lines = [ln for ln in p.stdout.splitlines() if ln.startswith("{")]
            c.check(p.returncode == 0 and len(lines) >= 16, f"{args.client} driver ran ({len(lines)} checks, exit {p.returncode})")
            for ln in lines:
                r = json.loads(ln)
                c.check(r.get("ok") is True, f"{args.client}: {r.get('name')} ({str(r.get('detail', ''))[:120]!r})")
            # The prompt-log check below looks for this text; the driver sends "say hi".
            prompt_text = "say hi"

        # SECURITY: no key, token or prompt reaches a log or a CLI output (CWE-532).
        texts = outputs + [f.read_text(errors="replace") for f in work.glob("*.log")]
        leaked = [s[:6] + "..." for s in secrets_seen if any(s in t for t in texts)]
        c.check(not leaked, f"no key or token in any output or log {leaked or ''}")
        prompt_leak = [f.name for f in work.glob("*.log") if prompt_text in f.read_text(errors="replace")]
        c.check(not prompt_leak, f"no prompt text in the gateway, node or mock logs {prompt_leak or ''}")
        print(f"client-sdk-e2e ({args.client} client): {c.passed} passed, {c.failed} failed")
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


def _plain_ok(url: str) -> bool:
    """True when the loopback mock answers 200 (plain http; the mock is test-only and loopback-only)."""
    import urllib.error
    import urllib.request

    try:
        with urllib.request.urlopen(url, timeout=2) as r:  # noqa: S310 - loopback URL built by this script
            return r.status == 200
    except (urllib.error.URLError, OSError):
        return False


if __name__ == "__main__":
    sys.exit(main())
