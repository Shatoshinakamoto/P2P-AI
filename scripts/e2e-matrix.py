#!/usr/bin/env python3
"""Portable real-Ollama gateway x node E2E matrix (Windows, Linux, macOS).

Requires a running local Ollama with --model already available, Python dependencies
for NodeBridge, and the selected language toolchains. Secrets are ephemeral.
"""
from __future__ import annotations

import argparse
import json
import os
import platform
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
GATEWAYS = ("go", "python", "rust", "ts")
NODES = ("python", "ts", "go", "rust", "cpp")
GATEWAY_ID = "p2p-gateway"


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
                    and online[0].get("name") == expected_name
                    and expected_model in online[0].get("models", [])):
                return
        except Exception:
            pass
        time.sleep(0.5)
    raise TimeoutError(
        f"expected exactly one online node named {expected_name!r} advertising {expected_model!r}; "
        f"last gateway status={last!r}; see {log_path}"
    )


def check_imports():
    missing = []
    for module in ("aiohttp", "cryptography"):
        try:
            __import__(module)
        except ImportError:
            missing.append(module)
    if missing:
        raise RuntimeError("Install NodeBridge dependencies first: python -m pip install -r P2P-AI-Gateways/NodeBridge/requirements.txt")


def build_gateway(lang, work):
    root = ROOT / "P2P-AI-Gateways"
    suffix = ".exe" if os.name == "nt" else ""
    if lang == "go":
        out = work / ("gateway-go" + suffix)
        run(["go", "build", "-o", out, "./cmd/gateway"], root / "Go")
        return [str(out)], root / "Go"
    if lang == "rust":
        run(["cargo", "build", "--release", "--manifest-path", root / "Rust" / "Cargo.toml"], ROOT)
        return [str(root / "Rust" / "target" / "release" / ("p2p-gateway" + suffix))], ROOT
    if lang == "ts":
        run(["npm", "ci"], root / "TypeScript")
        run(["npm", "run", "build"], root / "TypeScript")
        return ["node", "dist/src/main.js"], root / "TypeScript"
    if lang == "python":
        return [sys.executable, "-m", "p2p_gateway"], root / "Python"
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


def bridge_public_key(log_path, proc, timeout=15):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        if proc.poll() is not None:
            raise RuntimeError(f"NodeBridge exited ({proc.returncode}); see {log_path}")
        try:
            text = log_path.read_text(encoding="utf-8", errors="replace")
        except OSError:
            text = ""
        for line in text.splitlines():
            marker = "gateway_public_key_hex="
            if marker in line:
                value = line.split(marker, 1)[1].strip().split()[0]
                if len(value) == 64:
                    return value
        time.sleep(0.2)
    raise TimeoutError(f"NodeBridge did not publish its public key; see {log_path}")


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--gateways", default="go", help="comma-separated gateway languages or all")
    ap.add_argument("--nodes", default="all", help="comma-separated node languages or all")
    ap.add_argument("--model", default="granite4:3b")
    ap.add_argument("--ollama-url", default=os.environ.get("OLLAMA_HOST", "http://127.0.0.1:11434"))
    ap.add_argument("--timeout", type=int, default=300)
    a = ap.parse_args()
    gateways = list(GATEWAYS) if a.gateways.lower() == "all" else [x.strip().lower() for x in a.gateways.split(",") if x.strip()]
    nodes = list(NODES) if a.nodes.lower() == "all" else [x.strip().lower() for x in a.nodes.split(",") if x.strip()]
    if not gateways or not nodes or set(gateways) - set(GATEWAYS) or set(nodes) - set(NODES):
        ap.error("choose gateways from go,python,rust,ts and nodes from python,ts,go,rust,cpp")
    check_imports()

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
                gp, bp = port(), port()
                admin = "admin-" + secrets.token_urlsafe(32)
                enroll = "enroll-" + secrets.token_urlsafe(32)
                signing = "sign-" + secrets.token_urlsafe(32)
                env = os.environ.copy()
                env.update({"GATEWAY_LISTEN": f"127.0.0.1:{gp}", "GATEWAY_ADMIN_KEY": admin,
                            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
                            "GATEWAY_OLLAMA_URL": "",
                            "GATEWAY_HEARTBEAT_TIMEOUT_SEC": "30"})
                env["PYTHONUNBUFFERED"] = "1"
                gw_log = work / f"{gw}-{nd}-gateway.log"
                gw_proc = start(gw_cmd, gw_cwd, env, gw_log, handles)
                procs.append(gw_proc)
                gw_url = f"http://127.0.0.1:{gp}"
                wait_health(gw_url + "/health", gw_proc, gw_log)

                bridge_env = env.copy()
                bridge_env.update({"BRIDGE_LISTEN": f"127.0.0.1:{bp}", "BRIDGE_GATEWAY_URL": gw_url,
                                   "BRIDGE_ENDPOINT_BASE": f"http://127.0.0.1:{bp}",
                                   "BRIDGE_ENROLL_TOKEN": enroll, "BRIDGE_SIGNING_KEY": signing,
                                   "BRIDGE_GATEWAY_ID": GATEWAY_ID,
                                   "BRIDGE_KEY_FILE": str(work / f"{gw}-{nd}-bridge.key")})
                bridge_log = work / f"{gw}-{nd}-bridge.log"
                bridge_cwd = ROOT / "P2P-AI-Gateways" / "NodeBridge"
                bridge_proc = start([sys.executable, "-m", "p2p_nodebridge"], bridge_cwd,
                                    bridge_env, bridge_log, handles)
                procs.append(bridge_proc)
                bridge_url = f"http://127.0.0.1:{bp}"
                wait_health(bridge_url + "/health", bridge_proc, bridge_log)
                pub = bridge_public_key(bridge_log, bridge_proc)

                node_env = env.copy()
                node_env["P2P_NODE_GPU_PROBE"] = "0"
                node_cfg = {
                    "node_name": f"{nd}-node", "gateway_url": bridge_url, "gateway_id": GATEWAY_ID,
                    "gateway_public_key_hex": pub,
                    "identity_key_file": str(work / f"{gw}-{nd}-node.key"),
                    "ollama_url": a.ollama_url.rstrip("/"), "mode": "PUBLIC",
                    "allowed_models": [a.model], "heartbeat_interval_s": 0.5,
                    "max_cpu_util_pct": 100, "max_gpu_util_pct": 100,
                    "status_listen": f"127.0.0.1:{port()}",
                    "hardware": {"cpu_cores": os.cpu_count() or 2, "ram_gb": 16, "gpus": []}
                }
                cfg_path = work / f"{gw}-{nd}-node.json"
                cfg_path.write_text(json.dumps(node_cfg, indent=2), encoding="utf-8")
                if nd == "python":
                    node_args = nd_cmd + ["--config", str(cfg_path)]
                else:
                    node_args = nd_cmd + ["--config", str(cfg_path)]
                node_log = work / f"{gw}-{nd}-node.log"
                node_proc = start(node_args, nd_cwd, node_env, node_log, handles)
                procs.append(node_proc)
                wait_online(gw_url, admin, node_proc, node_log, node_cfg["node_name"], a.model)
                print(f"\n=== {label} ===", flush=True)
                check_env = os.environ.copy()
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
    # These identities are throw-away test credentials. Keep diagnostics, never private keys.
    for key_file in work.glob("*.key"):
        try:
            key_file.unlink()
        except OSError:
            pass
    print(f"Logs retained at: {work} (ephemeral private keys removed)")
    return 0 if summary and all(x.startswith("PASS ") for x in summary) else 1


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (RuntimeError, OSError, subprocess.CalledProcessError, TimeoutError) as exc:
        print("ERROR:", exc, file=sys.stderr)
        raise SystemExit(1)
