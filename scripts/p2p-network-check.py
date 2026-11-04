#!/usr/bin/env python3
"""Assert that only the provider node can reach the P2P Ollama service."""
from __future__ import annotations

import argparse
import subprocess
import os
import sys
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--project", default="p2p-ai-p2p-test")
    ap.add_argument("--env-file", default="deploy/.env")
    ap.add_argument("--compose-file", default="docker-compose.yml")
    args = ap.parse_args()
    base = ["docker", "compose", "-p", args.project, "-f", str(ROOT / args.compose_file)]
    env_file = ROOT / args.env_file
    if env_file.exists():
        base += ["--env-file", str(env_file)]
    base += ["--profile", "p2p-node"]
    # A missing/stopped container must not be misreported as a successful deny rule.
    required = {
        "gateway": ["sh", "-c", "command -v wget >/dev/null"],
        "bridge": ["python", "-c", "import socket"],
        "web": ["node", "-e", "process.exit(0)"],
        "ingress": ["sh", "-c", "command -v wget >/dev/null"],
        "p2p-node": ["python", "-c", "import urllib.request"],
    }
    for service, command in required.items():
        running = subprocess.run(base + ["ps", "--status", "running", "-q", service],
                                 cwd=ROOT, capture_output=True, text=True)
        ready = subprocess.run(base + ["exec", "-T", service] + command,
                               cwd=ROOT, capture_output=True, text=True) if running.stdout.strip() else None
        if not running.stdout.strip() or ready is None or ready.returncode != 0:
            print(f"FAIL network isolation preflight: {service} is not running or probe tool is unavailable", file=sys.stderr)
            return 1
    probes = [
        ("gateway", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://p2p-ollama:11434/api/version"], False),
        ("bridge", ["python", "-c", "import socket; socket.create_connection(('p2p-ollama',11434),timeout=2)"], False),
        ("web", ["node", "-e", "require('dns').lookup('p2p-ollama', e => process.exit(e ? 1 : 0))"], False),
        ("ingress", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://p2p-ollama:11434/api/version"], False),
        ("p2p-node", ["python", "-c", "import urllib.request; urllib.request.urlopen('http://p2p-ollama:11434/api/version',timeout=3)"], True),
        ("web", ["node", "-e", "fetch('http://gateway:8080/health').then(r=>process.exit(r.status===200?0:1)).catch(()=>process.exit(1))"], True),
        ("gateway", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://bridge:8090/health"], True),
        ("bridge", ["python", "-c", "import json,urllib.request; d=json.load(urllib.request.urlopen('http://127.0.0.1:8090/health',timeout=3)); raise SystemExit(0 if d.get('nodes',0)>0 else 1)"], True),
        ("node-to-bridge", ["python", "-c", "import urllib.request; urllib.request.urlopen('http://bridge:8090/health',timeout=3)"], True),
        ("node-to-gateway", ["python", "-c", "import urllib.request; urllib.request.urlopen('http://gateway:8080/health',timeout=2)"], False),
        ("web", ["node", "-e", "fetch('http://bridge:8090/health').then(()=>process.exit(0)).catch(()=>process.exit(1))"], False),
        ("bridge", ["python", "-c", "import socket; socket.create_connection(('web',3000),timeout=2)"], False),
    ]
    failed = 0
    for service, command, should_connect in probes:
        result = subprocess.run(base + ["exec", "-T", service] + command, cwd=ROOT, capture_output=True, text=True)
        passed = (result.returncode == 0) == should_connect
        label = "can reach provider Ollama" if should_connect else "cannot reach provider Ollama"
        print(("PASS " if passed else "FAIL ") + f"network isolation: {service} {label}", flush=True)
        if not passed:
            failed += 1
            detail = (result.stderr or result.stdout).strip()
            if detail:
                print(detail[:500], file=sys.stderr)
    print(f"{len(probes)-failed}/{len(probes)} network isolation checks passed", flush=True)

    # Verify that Docker Desktop/Linux host port publishing reaches both fixed proxy listeners.
    gateway_port = os.environ.get("P2P_GATEWAY_HOST_PORT", "8080")
    web_port = os.environ.get("P2P_WEB_HOST_PORT", "3000")
    host_routes = [
        ("gateway ingress", f"http://127.0.0.1:{gateway_port}/health"),
        ("web ingress", f"http://127.0.0.1:{web_port}/"),
    ]
    for label, url in host_routes:
        try:
            with urllib.request.urlopen(url, timeout=5) as response:
                passed = response.status == 200
                detail = response.status
        except Exception as exc:
            passed = False
            detail = type(exc).__name__
        print(("PASS " if passed else "FAIL ") + f"host port: {label} ({detail})", flush=True)
        if not passed:
            failed += 1
    print(f"{len(probes)+len(host_routes)-failed}/{len(probes)+len(host_routes)} total P2P network/ingress checks passed", flush=True)
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
