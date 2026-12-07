#!/usr/bin/env python3
"""End-to-end check of the built-in native sandbox (ADR-057; docs/commands/native-sandbox-e2e.md).

Purpose: prove on a real Linux or Windows computer, with no container engine, that a project's copy is placed on a
runner that confines every step with p2p-nativebox, and that a workspace tool runs there inside the sandbox:

    client --(REST)--> gateway --(signed commands)--> Go node --(Unix socket | loopback TCP)--> p2psandbox
                                                                   --(argv | JSON on stdin)--> p2p-nativebox --> job

Linux uses backend linux-native (Landlock, seccomp, namespaces) over a Unix socket (sandbox_socket); Windows uses
backend windows-mxc (Microsoft MXC ProcessContainer) over loopback TCP (sandbox_addr). These are the same wirings
the desktop app's Built-in engine writes (P2P-AI-Desktop/core/src/builtin.rs).

Checks (with --packs-dir also: the record lists the pack's toolchain, `node` from the pack runs inside the
sandbox, and a step cannot write into the packs folder): the runner passes its start-up proof and reports isolation host-os with the native backend; the node
attaches; the copy is placed on that backend; a tool command reads the project's file inside the copy; the command
cannot read a secret file beside the work folder, cannot write outside its copy, and cannot open a loopback
connection to the gateway; the copies list names the backend.

Inputs: the checkout (gateway, node and runner are built from it), --helper (a built p2p-nativebox), --keep.
Outputs: PASS/FAIL lines and a summary; exit 0 when every check passed, 1 otherwise, 2 on a setup error.

Trust boundaries: loopback only, ephemeral ports. Keys and tokens are generated per run with a CSPRNG, kept in a
private temp folder and never printed (CWE-532). The helper is copied into the private work folder so its file is
owned by this user and not writable by others (the runner refuses otherwise, CWE-732).

Security notes: test-only; argument lists only, never a shell on the host (CWE-78; the sh/cmd commands below run
inside the sandbox on purpose); every child is stopped in a finally block; nothing is downloaded (the model is the
test-only mock Ollama), except with --packs-dir, which installs the pinned Node.js toolchain pack (ADR-057 NB5) with
`p2psandbox --install-packs` (HTTPS, SHA-256 checked against the pin). Must run as a non-root user on Linux.
Dependencies: Python standard library, the helpers of scripts/selftrain_e2e.py and codex_windows_e2e.py, Go.
"""
from __future__ import annotations

import argparse
import http.client as httpclient
import json
import os
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from codex_windows_e2e import commit  # noqa: E402
from selftrain_e2e import ROOT, Checks, build, child_env, free_port, http, node_command, wait_for  # noqa: E402

WINDOWS = os.name == "nt"
GATEWAY_ID = "native-sandbox-e2e"
MOCK_MODEL = "mock-model:1b"
FILE_TEXT = "hello from the native copy"
HELPER_NAME = "p2p-nativebox.exe" if WINDOWS else "p2p-nativebox"
BACKEND = "windows-mxc" if WINDOWS else "linux-native"
OS_NAME = "windows" if WINDOWS else "linux"
# The Linux copy is a project's default copy: its sync takes no "os" (the API refuses os=linux).
SYNC_BODY = {"os": "windows"} if WINDOWS else {}
SYNC_QUERY = "?os=windows" if WINDOWS else ""


def unix_get(sock: Path, path: str) -> dict | None:
    """GET `path` from the runner's Unix socket and return the JSON answer, or None.

    SECURITY: the socket path is the one this script created in its private folder; the answer is size-capped.
    """
    class Conn(httpclient.HTTPConnection):
        def connect(self):
            self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            self.sock.settimeout(5)
            self.sock.connect(str(sock))
    try:
        c = Conn("localhost", timeout=5)
        c.request("GET", path)
        r = c.getresponse()
        return json.loads(r.read(1 << 20)) if r.status == 200 else None
    except (OSError, ValueError, httpclient.HTTPException):
        return None


def runner_env(work: Path, extra: dict) -> dict:
    """The runner's environment, from scratch. Windows keeps SYSTEMROOT (sockets) and the real LOCALAPPDATA."""
    env = {"PATH": os.environ.get("PATH", ""), "HOME": str(work)}
    if WINDOWS:
        for k in ("SYSTEMROOT", "LOCALAPPDATA", "USERPROFILE", "TEMP", "TMP"):
            if k in os.environ:
                env[k] = os.environ[k]
    env.update(extra)
    return env


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--helper", required=True, help=f"absolute path of a built {HELPER_NAME}")
    ap.add_argument("--keep", action="store_true", help="keep the work folder and logs")
    ap.add_argument("--web", choices=["brokered", "unsandboxed"], default=None,
                    help="Linux: also run the built-in web runner (p2pweb --native-host, ADR-057 NB7) and check web_fetch")
    ap.add_argument("--packs-dir", default="", help="absolute folder for toolchain packs: install the node pack there "
                    "(downloads it once) and check that jobs can run it")
    args = ap.parse_args()
    if not WINDOWS and os.geteuid() == 0:
        print("run this check as a non-root user: the runner refuses root", file=sys.stderr)
        return 2
    src = Path(args.helper)
    if not src.is_absolute() or src.name != HELPER_NAME or not src.is_file():
        print(f"--helper must be the absolute path of {HELPER_NAME}", file=sys.stderr)
        return 2
    packs_dir = Path(args.packs_dir) if args.packs_dir else None
    if packs_dir is not None and not packs_dir.is_absolute():
        print("--packs-dir must be an absolute path", file=sys.stderr)
        return 2
    if args.web and WINDOWS:
        print("--web is Linux only (the Windows web runner is not built yet)", file=sys.stderr)
        return 2
    if shutil.which("go") is None:
        print("the Go toolchain is required", file=sys.stderr)
        return 2
    work = Path(tempfile.mkdtemp(prefix="native-e2e-"))
    if WINDOWS:
        # SECURITY: a fresh folder under LOCALAPPDATA inherits the profile's user-only ACL (see codex_windows_e2e).
        run_root = Path(os.environ["LOCALAPPDATA"]) / "P2P-AI" / ("native-e2e-" + secrets.token_hex(4))
        run_root.mkdir(parents=True)
    else:
        run_root = work / "runner-work"
        run_root.mkdir(mode=0o700)
    procs: list[subprocess.Popen] = []
    logs = []
    c = Checks()
    flags = subprocess.CREATE_NO_WINDOW if WINDOWS else 0
    try:
        built = build("go", None, work)
        if built is None:
            return 2
        gw_bin, node_bin = built
        sb_bin = work / ("p2psandbox.exe" if WINDOWS else "p2psandbox")
        r = subprocess.run(["go", "build", "-o", str(sb_bin), "./cmd/p2psandbox"], cwd=ROOT / "P2P-AI-Nodes" / "Go",
                           capture_output=True, text=True)
        web_bin = work / "p2pweb"
        if r.returncode == 0 and args.web:
            # CGO off, as release builds: a static runner needs no system libraries inside the sandbox.
            r = subprocess.run(["go", "build", "-o", str(web_bin), "./cmd/p2pweb"], cwd=ROOT / "P2P-AI-Nodes" / "Go",
                               capture_output=True, text=True, env={**os.environ, "CGO_ENABLED": "0"})
        if r.returncode != 0:
            print(r.stderr[-2000:], file=sys.stderr)
            return 2
        bindir = work / "native-bin"
        bindir.mkdir()
        helper = bindir / HELPER_NAME
        shutil.copyfile(src, helper)
        if not WINDOWS:
            helper.chmod(0o755)  # SECURITY: owner-writable only (the runner checks this, CWE-732)
        # A secret beside the runner's work folder: no step may read it.
        secret = work / "outside-secret.txt"
        secret_text = "outside-" + secrets.token_hex(8)
        secret.write_text(secret_text)
        outside_write = work / "outside-write.txt"

        admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
        gw_port, node_port, ol_port = free_port(), free_port(), free_port()
        token_file = work / "enroll.token"
        token_file.write_text(enroll)

        def start(name: str, argv: list[str], env: dict, cwd: Path) -> subprocess.Popen:
            log = open(work / f"{name}.log", "wb")
            logs.append(log)
            p = subprocess.Popen(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=log,
                                 stderr=subprocess.STDOUT, creationflags=flags)
            procs.append(p)
            return p

        start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")],
              child_env(work, {"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": MOCK_MODEL,
                               "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1"}), ROOT / "deploy")
        gw_env = child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
            "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}", "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"),
            "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            # Workspace copies, tools, exec for every key, and host runners (the native runner is isolation host-os).
            "GATEWAY_WORKSPACE_SYNC": "true", "GATEWAY_WORKSPACE_TOOLS": "true", "GATEWAY_EXEC": "all",
            "GATEWAY_AGENT_RUNS": "true", "GATEWAY_ACCEPT_HOST_RUNNERS": "true",
            **({"GATEWAY_NET_TOOLS": "all"} if args.web else {}),
            # SECURITY-WARNING: the unsandboxed web runner is accepted only with this explicit opt-in (test only).
            **({"GATEWAY_NET_ACCEPT_UNCONFINED": "true"} if args.web == "unsandboxed" else {})})
        gw = start("gateway", [str(gw_bin)], gw_env, work)
        gw_url = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: http(gw_url + "/health")[0] == 200 or gw.poll() is not None, 30) \
                or gw.poll() is not None:
            print("the gateway did not start; see gateway.log with --keep", file=sys.stderr)
            return 2
        pub = wait_for("gateway public key", lambda: (work / "gateway_public_key_hex").exists()
                       and (work / "gateway_public_key_hex").read_text().strip(), 10)
        if not pub:
            return 2

        # The runner, wired the way the desktop's Built-in engine wires it (builtin.rs runner_env).
        sb_env = {"P2P_SANDBOX_GATEWAY_ID": GATEWAY_ID,
                  "P2P_SANDBOX_GATEWAY_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
                  "P2P_SANDBOX_BACKEND": BACKEND, "P2P_SANDBOX_NATIVEBOX": str(helper),
                  "P2P_SANDBOX_WORK_DIR": str(run_root)}
        if WINDOWS:
            sb_port = free_port()
            sb_env["P2P_SANDBOX_LISTEN"] = f"127.0.0.1:{sb_port}"
            sandbox_cfg = {"sandbox_addr": f"127.0.0.1:{sb_port}"}
            info_fn = lambda: http(f"http://127.0.0.1:{sb_port}/v1/sandbox/info")[1]  # noqa: E731
        else:
            sock = work / "run" / "sandbox.sock"
            sock.parent.mkdir(mode=0o700)
            sb_env.update({"P2P_SANDBOX_SOCKET": str(sock), "P2P_SANDBOX_CONFINE": "require"})
            sandbox_cfg = {"sandbox_socket": str(sock)}
            info_fn = lambda: sock.exists() and unix_get(sock, "/v1/sandbox/info")  # noqa: E731
        if packs_dir is not None:
            # The install step needs the network (and the caller's proxy and CA settings); the runner itself does not.
            r = subprocess.run([str(sb_bin), "--install-packs", "--packs", "node"], capture_output=True, text=True,
                               env={**os.environ, "P2P_SANDBOX_PACKS_DIR": str(packs_dir)}, timeout=1800)
            c.check(r.returncode == 0, f"packs: p2psandbox --install-packs node ({r.returncode}) {r.stdout.strip()[:200]}"
                    f"{r.stderr.strip()[-300:]}")
            if r.returncode != 0:
                return 1
            sb_env["P2P_SANDBOX_PACKS_DIR"] = str(packs_dir)
        sb = start("p2psandbox", [str(sb_bin)], runner_env(work, sb_env), work)
        info = wait_for("runner info", lambda: sb.poll() is None and info_fn(), 180)
        c.check(bool(info) and info.get("backend") == BACKEND and info.get("isolation") == "host-os",
                f"runner: passed its start-up proof, record {(info or {}).get('isolation')}/{(info or {}).get('backend')}")
        if not info:
            return 1

        web_cfg = {}
        if args.web:
            web_sock = work / "run" / "web.sock"
            web_env = {"P2P_WEB_SOCKET": str(web_sock), "P2P_WEB_GATEWAY_ID": GATEWAY_ID,
                       "P2P_WEB_GATEWAY_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
                       "P2P_WEB_NATIVE": args.web, "P2P_WEB_NATIVEBOX": str(helper),
                       "P2P_WEB_WORK_DIR": str(work / "web-work")}
            start("p2pweb", [str(web_bin), "--native-host"], runner_env(work, web_env), work)
            winfo = wait_for("web runner info", lambda: web_sock.exists() and unix_get(web_sock, "/v1/web/info"), 60)
            want = "internal" if args.web == "brokered" else "unconfined"
            c.check(bool(winfo) and winfo.get("network") == want,
                    f"web: the built-in web runner reports network {(winfo or {}).get('network')} (want {want})")
            web_cfg = {"web_socket": str(web_sock)}
            if args.web == "unsandboxed":
                web_cfg["web_allow_unconfined"] = True
        cfg = {"node_name": "native-node", "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
               "gateway_public_key_hex": pub, "identity_key_file": str(work / "native-node.key"),
               "enroll_token_file": str(token_file), "ollama_url": f"http://127.0.0.1:{ol_port}",
               "heartbeat_interval_s": 1, "status_listen": f"127.0.0.1:{free_port()}",
               "hardware": {"cpu_cores": 4, "ram_gb": 16}, "allowed_models": [MOCK_MODEL],
               "workspace_root": str(work / "node-ws"), **sandbox_cfg, **web_cfg}
        (work / "node-ws").mkdir()
        cfg_path = work / "native-node.json"
        cfg_path.write_text(json.dumps(cfg))
        argv, env = node_command("go", node_bin, work, cfg_path)
        start("node", argv, env, work)

        def attached():
            _, body = http(gw_url + "/v1/admin/nodes/attached", key=admin)
            for n in (body or {}).get("nodes") or []:
                if str(n.get("node_name", "")).startswith("native-node") and n.get("capabilities_received"):
                    return n
            return None
        node = wait_for("node attached with capabilities", attached, 120)
        c.check(bool(node), "gateway: the node (wired to the native runner) is attached and sent capabilities")
        if not node:
            return 1

        st, kb = http(gw_url + "/v1/admin/keys", "POST", admin, body={"name": "owner"})
        key = (kb or {}).get("key", "")
        st, pj = http(gw_url + "/v1/projects", "POST", key, body={"name": "Native"})
        pid = (pj or {}).get("id", "")
        if not key or not pid:
            print(f"could not create the key or project ({st})", file=sys.stderr)
            return 2
        files = {"a.txt": FILE_TEXT.encode()}
        if WINDOWS:
            files["P2P-AI.md"] = ("---\np2p_flow: 1\nwindows:\n  backends: [" + BACKEND + "]\n---\n").encode()
        st, _ = commit(gw_url, key, pid, 0, files)
        c.check(st in (200, 201), f"project: files committed ({st})")

        # A new runner is confirmed with a probe job first; until then a sync answers 503 "still being probed".
        deadline = time.monotonic() + 120
        while True:
            st, sy = http(f"{gw_url}/v1/projects/{pid}/workspace/sync", "POST", key, 30, SYNC_BODY)
            if not (st == 503 and "still being probed" in json.dumps(sy)) or time.monotonic() > deadline:
                break
            time.sleep(3)
        c.check(st == 202, f"sync: {OS_NAME} copy placed on the native runner ({st} {json.dumps(sy)[:200]})")
        ready = wait_for("copy ready", lambda: (http(f"{gw_url}/v1/projects/{pid}/workspace/sync{SYNC_QUERY}",
                                                     key=key)[1] or {}).get("state") == "ready", 120)
        c.check(bool(ready), f"sync: the {OS_NAME} copy is ready")

        tool = f"{gw_url}/v1/projects/{pid}/workspace/tools/{OS_NAME}.exec.run_command"

        def run(argv: list[str]) -> tuple[int, str]:
            st, out = http(tool, "POST", key, 180, {"arguments": {"argv": argv}})
            return st, json.dumps(out)

        if WINDOWS:
            cmd_read, cmd_secret = ["cmd.exe", "/d", "/c", "type a.txt"], ["cmd.exe", "/d", "/c", f"type \"{secret}\""]
            cmd_write = ["cmd.exe", "/d", "/c", f"echo x> \"{outside_write}\""]
            cmd_net = ["curl.exe", "-s", "-m", "5", f"{gw_url}/health"]
        else:
            cmd_read, cmd_secret = ["/bin/sh", "-c", "cat a.txt"], ["/bin/cat", str(secret)]
            cmd_write = ["/bin/sh", "-c", f"echo x > '{outside_write}'"]
            cmd_net = [sys.executable, "-I", "-c",
                       f"import socket; socket.create_connection(('127.0.0.1', {gw_port}), 5); print('CONNECTED')"]
        st, out = run(cmd_read)
        c.check(st == 200 and FILE_TEXT in out, f"tool: run_command read a.txt inside the copy ({st})")
        print("  run_command answer:", out[:300])
        st, out = run(cmd_secret)
        c.check(st == 200 and secret_text not in out, f"tool: a file outside the copy cannot be read ({st})")
        st, out = run(cmd_write)
        c.check(st == 200 and not outside_write.exists(), f"tool: a file outside the copy cannot be written ({st})")
        st, out = run(cmd_net)
        # Judge by the step's own output and exit code only: the answer also echoes the argv.
        res = (json.loads(out) or {}).get("structured") or {} if out != "null" else {}
        c.check(st == 200 and res.get("exit_code") not in (0, None) and "CONNECTED" not in str(res.get("stdout"))
                and '"ok"' not in str(res.get("stdout")),
                f"tool: no loopback connection to the gateway ({st})")
        print("  network answer:", out[-400:])

        if packs_dir is not None:
            tc = json.dumps(((info or {}).get("platform") or {}).get("toolchains"))
            c.check('"runtime": "node"' in tc, f"packs: the runner's record lists the node toolchain ({tc[:160]})")
            st, out = run(["node", "-e", "console.log('pack-node ' + (6 * 7))"])
            c.check(st == 200 and "pack-node 42" in out, f"packs: node from the pack runs inside the sandbox ({st})")
            print("  node answer:", out[:300])
            probe = str(packs_dir / "written-by-job")
            st, out = run(["node", "-e", f"require('fs').writeFileSync({json.dumps(probe)}, 'x')"])
            c.check(st == 200 and not Path(probe).exists(), f"packs: a step cannot write into the packs folder ({st})")

        if args.web:
            wtool = f"{gw_url}/v1/projects/{pid}/workspace/tools/web_fetch"
            st, out = http(wtool, "POST", key, 90, {"arguments": {"url": "https://docs.python.org/3/", "max_chars": 2000}})
            body = json.dumps(out)
            c.check(st == 200 and "Python" in body and not (out or {}).get("is_error"),
                    f"web: web_fetch of a documentation page through the built-in runner and its proxy ({st})")
            print("  web_fetch answer:", body[:300])
            st, out = http(wtool, "POST", key, 60, {"arguments": {"url": "http://192.168.1.1/"}})
            body = json.dumps(out)
            c.check(st != 200 or (out or {}).get("is_error") or "invalid_url" in body or "private" in body,
                    f"web: a private address is refused ({st})")
            print("  private answer:", body[:300])

        _, cp = http(f"{gw_url}/v1/projects/{pid}/copies", key=key)
        c.check(BACKEND in json.dumps(cp), f"copies: the {OS_NAME} copy names backend {BACKEND}")
        print("  copies answer:", json.dumps(cp)[:400])
    finally:
        for p in procs:
            if p.poll() is None:
                p.terminate()
        for p in procs:
            try:
                p.wait(timeout=10)
            except subprocess.TimeoutExpired:
                p.kill()
        for log in logs:
            log.close()
        if args.keep:
            print(f"kept: {work}")
        else:
            shutil.rmtree(work, ignore_errors=True)
        shutil.rmtree(run_root, ignore_errors=True)
    print(f"summary: {c.passed} passed, {c.failed} failed")
    return 0 if c.failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
