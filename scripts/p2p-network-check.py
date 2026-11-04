#!/usr/bin/env python3
"""Assert that only the provider node can reach the P2P Ollama service."""
from __future__ import annotations

import argparse
import subprocess
import sys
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
    probes = [
        ("gateway", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://p2p-ollama:11434/api/version"], False),
        ("bridge", ["python", "-c", "import socket; socket.create_connection(('p2p-ollama',11434),timeout=2)"], False),
        ("web", ["node", "-e", "require('dns').lookup('p2p-ollama', e => process.exit(e ? 1 : 0))"], False),
        ("p2p-node", ["python", "-c", "import urllib.request; urllib.request.urlopen('http://p2p-ollama:11434/api/version',timeout=3)"], True),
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
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
