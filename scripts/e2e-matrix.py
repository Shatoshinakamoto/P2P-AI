#!/usr/bin/env python3
"""Portable real-Ollama gateway x node E2E matrix (Windows, Linux, macOS).

Purpose: start the Go gateway (the only gateway since ADR-030) on loopback, attach one node of each selected
language straight to the gateway's own node port (GATEWAY_NODE_LISTEN), and run scripts/e2e_check.py through
it. NodeBridge is gone: nodes enroll, prove their identity key and poll for signed jobs directly
(docs/api/node-port.md). One gateway and one node run per combination, then both stop.

Requires a running local Ollama with --model already available, Go (for the gateway) and the toolchains of the
selected node languages.

Security:
    - CWE-798 / CWE-532: admin key, enrollment token and signing key are random per combination and passed only
      through the gateway's environment. The enrollment token reaches nodes through an owner-only file
      (enroll_token_file), never argv or the node's environment. Throw-away keys and tokens are deleted at the end.
    - NIST SC-7: the gateway API, its node port and the node status listeners bind to 127.0.0.1 only.
    - CWE-78: every child is started from a fixed argument list, never through a shell.
    - Fail closed: a combination passes only when exactly the intended node is online with the model.
"""
from __future__ import annotations

import argparse
import json
import os
import secrets
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
# The Go gateway is the only gateway (ADR-030). "--gateways go" is still accepted so older callers keep working.
GATEWAYS = ("go",)
NODES = ("python", "ts", "go", "rust", "cpp")
GATEWAY_ID = "p2p-gateway"
HEX = set("0123456789abcdef")


def run(args, cwd=None, env=None):
    print("+", " ".join(map(str, args)), flush=True)
    subprocess.run(list(map(str, args)), cwd=cwd, env=env, check=True)


def port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def request(url, method="GET", body=None, headers=None, timeout=3):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(url, data=data, method=method, headers=headers or {})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            raw = r.read()
            return r.status, json.loads(raw) if raw else {}, dict(r.headers)
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            parsed = json.loads(raw) if raw else {}
        except ValueError:
            parsed = raw.decode(errors="replace")
        return e.code, parsed, dict(e.headers)


def wait_health(url, proc, log_path, timeout=45):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        if proc.poll() is not None:
            raise RuntimeError(f"process exited ({proc.returncode}); see {log_path}")
        try:
            status, _, _ = request(url, timeout=2)
            if status == 200:
                return
        except Exception:
            pass
        time.sleep(0.4)
    raise TimeoutError(f"health timeout: {url}; see {log_path}")


def is_expected_name(name, expected):
    """True for the name the Go gateway gives an attached node: ``<node_name>-<6 hex of its peer id>``.

    Security: an exact prefix plus a 6-character lowercase-hex suffix, so a static or stray peer never counts
    (the same rule as deploy/smoke.py is_live_node).
    """
    if not isinstance(name, str) or not name.startswith(expected + "-"):
        return False
    suffix = name[len(expected) + 1:]
    return len(suffix) == 6 and set(suffix) <= HEX


def wait_online(url, admin, proc, log_path, expected_name, expected_model, timeout=45):
    """Require exactly the intended worker; never accept a static/fallback peer."""
    end = time.monotonic() + timeout
    last = {}
    while time.monotonic() < end:
        if proc.poll() is not None:
            raise RuntimeError(f"node exited ({proc.returncode}); see {log_path}")
        try:
            status, data, _ = request(url + "/v1/status", headers={"Authorization": "Bearer " + admin})
            last = data if isinstance(data, dict) else {}
            nodes = last.get("nodes", [])
            online = [n for n in nodes if n.get("online")]
            if (status == 200 and len(nodes) == 1 and len(online) == 1
                    and is_expected_name(online[0].get("name", ""), expected_name)
                    and expected_model in online[0].get("models", [])):
                return
        except Exception:
            pass
        time.sleep(0.5)
    raise TimeoutError(
        f"expected exactly one online node named {expected_name!r}-<6 hex> advertising {expected_model!r}; "
        f"last gateway status={last!r}; see {log_path}"
    )


def build_gateway(lang, work):
    """Build the Go gateway into the run's temp folder and return (argv, working directory)."""
    root = ROOT / "P2P-AI-Gateways"
    suffix = ".exe" if os.name == "nt" else ""
    if lang == "go":
        out = work / ("gateway-go" + suffix)
        run(["go", "build", "-o", out, "./cmd/gateway"], root / "Go")
        return [str(out)], root / "Go"
    raise ValueError("unsupported gateway: " + lang)


def build_node(lang, work):
    root = ROOT / "P2P-AI-Nodes"
    suffix = ".exe" if os.name == "nt" else ""
    if lang == "go":
        out = work / ("p2pnode-go" + suffix)
        run(["go", "build", "-o", out, "./cmd/p2pnode"], root / "Go")
        return [str(out)], root / "Go", "config"
    if lang == "rust":
        run(["cargo", "build", "--release", "--manifest-path", root / "Rust" / "Cargo.toml"], ROOT)
        return [str(root / "Rust" / "target" / "release" / ("p2pnode" + suffix))], ROOT, "config"
    if lang == "ts":
        run(["npm", "ci"], root / "TypeScript")
        run(["npm", "run", "build"], root / "TypeScript")
        return ["node", "dist/src/cli.js"], root / "TypeScript", "config"
    if lang == "cpp":
        build = work / "cpp-node-build"
        run(["cmake", "-S", root / "CPP", "-B", build, "-G", "Ninja"], ROOT)
        run(["cmake", "--build", build, "--config", "Release"], ROOT)
        return [str(build / ("p2pnode" + suffix))], ROOT, "config"
    if lang == "python":
        return [sys.executable, "-m", "p2pnode"], root / "Python", "config"
    raise ValueError("unsupported node: " + lang)


def start(args, cwd, env, log_path, handles):
    log = open(log_path, "w", encoding="utf-8")
    handles.append(log)
    flags = subprocess.CREATE_NEW_PROCESS_GROUP if os.name == "nt" else 0
    return subprocess.Popen(args, cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                            stdout=log, stderr=subprocess.STDOUT, creationflags=flags)


def stop(proc):
    if proc is None or proc.poll() is not None:
        return
    proc.terminate()
    try:
        proc.wait(timeout=8)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait(timeout=5)


def gateway_public_key(pub_path, proc, log_path, timeout=15):
    """Read the gateway's node-command public key (64 hex) from GATEWAY_NODE_PUBKEY_FILE.

    The gateway writes it (temporary file + rename) at start-up. Only the public key is read here, never the
    private seed in GATEWAY_NODE_KEY_FILE.
    """
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        if proc.poll() is not None:
            raise RuntimeError(f"gateway exited ({proc.returncode}); see {log_path}")
        try:
            value = pub_path.read_text(encoding="ascii").strip().lower()
        except (OSError, UnicodeDecodeError):
            value = ""
        # SECURITY: allow-list the format before it goes into a node config (CWE-20).
        if len(value) == 64 and set(value) <= HEX:
            return value
        time.sleep(0.2)
    raise TimeoutError(f"gateway did not publish its node public key at {pub_path}; see {log_path}")


def write_secret(path, value):
    """Write a throw-away secret owner-only (0600 on POSIX); O_EXCL never follows an existing file (CWE-59)."""
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w", encoding="ascii") as f:
        f.write(value)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--gateways", default="go", help="go (the only gateway since ADR-030; kept for older callers)")
    ap.add_argument("--nodes", default="all", help="comma-separated node languages or all")
    ap.add_argument("--model", default="granite4:3b")
    ap.add_argument("--ollama-url", default=os.environ.get("OLLAMA_HOST", "http://127.0.0.1:11434"))
    ap.add_argument("--timeout", type=int, default=300)
    a = ap.parse_args()
    gateways = list(GATEWAYS) if a.gateways.lower() == "all" else [x.strip().lower() for x in a.gateways.split(",") if x.strip()]
    nodes = list(NODES) if a.nodes.lower() == "all" else [x.strip().lower() for x in a.nodes.split(",") if x.strip()]
    if not gateways or not nodes or set(gateways) - set(GATEWAYS) or set(nodes) - set(NODES):
        ap.error("the only gateway is go (ADR-030); choose nodes from python,ts,go,rust,cpp")

    # Verify the actual Ollama endpoint and warm the requested model before starting the matrix.
    status, version, _ = request(a.ollama_url.rstrip("/") + "/api/version", timeout=5)
    if status != 200:
        raise RuntimeError(f"Ollama unavailable at {a.ollama_url}: HTTP {status}")
    print("Ollama:", version, "| model:", a.model)
    status, result, _ = request(a.ollama_url.rstrip("/") + "/api/generate", "POST",
                                {"model": a.model, "prompt": "", "keep_alive": -1, "stream": False},
                                {"Content-Type": "application/json"}, timeout=a.timeout)
    if status != 200:
        raise RuntimeError(f"Could not load model {a.model}: {result}")

    work = Path(tempfile.mkdtemp(prefix="p2p-e2e-"))
    print("Logs and temporary identities:", work)
    built_gateways, built_nodes = {}, {}
    for lang in gateways:
        built_gateways[lang] = build_gateway(lang, work)
    for lang in nodes:
        built_nodes[lang] = build_node(lang, work)
    summary = []
    for gw in gateways:
        for nd in nodes:
            label = f"gateway={gw} node={nd}"
            procs, handles = [], []
            try:
                gw_cmd, gw_cwd = built_gateways[gw]
                nd_cmd, nd_cwd, _ = built_nodes[nd]
                gp, np_ = port(), port()
                admin = "admin-" + secrets.token_urlsafe(32)
                enroll = "enroll-" + secrets.token_urlsafe(32)
                signing = "sign-" + secrets.token_urlsafe(32)
                tag = f"{gw}-{nd}"
                pub_path = work / f"{tag}-gateway.pub"
                base_env = os.environ.copy()
                base_env["PYTHONUNBUFFERED"] = "1"
                env = base_env.copy()
                env.update({"GATEWAY_LISTEN": f"127.0.0.1:{gp}", "GATEWAY_ADMIN_KEY": admin,
                            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
                            "GATEWAY_ID": GATEWAY_ID,
                            # Built-in node port (replaces NodeBridge). SECURITY: loopback only; a node port
                            # reachable from other hosts needs GATEWAY_TLS_CERT/KEY (docs/api/node-port.md).
                            "GATEWAY_NODE_LISTEN": f"127.0.0.1:{np_}",
                            # SECURITY: the private seed is created 0600 by the gateway in this temp folder.
                            "GATEWAY_NODE_KEY_FILE": str(work / f"{tag}-gateway-node.key"),
                            "GATEWAY_NODE_PUBKEY_FILE": str(pub_path),
                            # One local test node and no operator; deploy/compose.yml tests approval on.
                            "GATEWAY_NODE_REQUIRE_APPROVAL": "false",
                            # No static Ollama node: only the attached node may serve (fail closed).
                            "GATEWAY_OLLAMA_URL": "",
                            "GATEWAY_HEARTBEAT_TIMEOUT_SEC": "30"})
                gw_log = work / f"{tag}-gateway.log"
                gw_proc = start(gw_cmd, gw_cwd, env, gw_log, handles)
                procs.append(gw_proc)
                gw_url = f"http://127.0.0.1:{gp}"
                wait_health(gw_url + "/health", gw_proc, gw_log)
                pub = gateway_public_key(pub_path, gw_proc, gw_log)
                token_path = work / f"{tag}-enroll.token"
                write_secret(token_path, enroll)

                # SECURITY: the node gets no gateway secrets in its environment (least privilege, CWE-526).
                node_env = base_env.copy()
                node_env["P2P_NODE_GPU_PROBE"] = "0"
                node_cfg = {
                    "node_name": f"{nd}-node", "gateway_url": f"http://127.0.0.1:{np_}", "gateway_id": GATEWAY_ID,
                    "gateway_public_key_hex": pub, "enroll_token_file": str(token_path),
                    "identity_key_file": str(work / f"{tag}-node.key"),
                    "ollama_url": a.ollama_url.rstrip("/"), "mode": "PUBLIC",
                    "allowed_models": [a.model], "heartbeat_interval_s": 0.5,
                    "max_cpu_util_pct": 100, "max_gpu_util_pct": 100,
                    "status_listen": f"127.0.0.1:{port()}",
                    "hardware": {"cpu_cores": os.cpu_count() or 2, "ram_gb": 16, "gpus": []}
                }
                cfg_path = work / f"{tag}-node.json"
                cfg_path.write_text(json.dumps(node_cfg, indent=2), encoding="utf-8")
                node_log = work / f"{tag}-node.log"
                node_proc = start(nd_cmd + ["--config", str(cfg_path)], nd_cwd, node_env, node_log, handles)
                procs.append(node_proc)
                wait_online(gw_url, admin, node_proc, node_log, node_cfg["node_name"], a.model)
                print(f"\n=== {label} ===", flush=True)
                check_env = base_env.copy()
                check_env["E2E_ADMIN_KEY"] = admin
                run([sys.executable, ROOT / "scripts" / "e2e_check.py", "--gateway", gw_url,
                     "--model", a.model], ROOT, check_env)
                summary.append("PASS " + label)
            except Exception as exc:
                print("ERROR", label, ":", exc, flush=True)
                summary.append("FAIL " + label + " :: " + str(exc))
            finally:
                for proc in reversed(procs):
                    stop(proc)
                for handle in handles:
                    handle.close()
    print("\n==== E2E MATRIX SUMMARY ====")
    for line in summary:
        print(line)
    # These identities and tokens are throw-away test credentials. Keep diagnostics, never secrets.
    for secret_file in list(work.glob("*.key")) + list(work.glob("*.token")):
        try:
            secret_file.unlink()
        except OSError:
            pass
    print(f"Logs retained at: {work} (ephemeral private keys and tokens removed)")
    return 0 if summary and all(x.startswith("PASS ") for x in summary) else 1


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (RuntimeError, OSError, subprocess.CalledProcessError, TimeoutError) as exc:
        print("ERROR:", exc, file=sys.stderr)
        raise SystemExit(1)
