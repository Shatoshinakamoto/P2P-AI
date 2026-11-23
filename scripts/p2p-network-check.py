#!/usr/bin/env python3
"""Assert that only the provider node can reach the P2P Ollama service.

Checks a running docker-compose.yml project (started by ``scripts/p2p.py docker-p2p``): exact
network membership of every service, that the node is attached to the gateway's node port, and
allowed/denied routes between services. Probes from the node run in a throw-away sidecar that
joins the node container's network namespace (``--network container:<id>``), because the Go,
Rust and C++ node images ship no Python or HTTP client. The sidecar sees exactly the node's
networks, has no capabilities, a read-only root filesystem and runs as the unprivileged user.
Exit 0 only when every check passes.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import time
import urllib.error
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


ROOT = Path(__file__).resolve().parents[1]


def canonical_network_names(networks: dict, project: str) -> set[str]:
    """Convert Compose-generated names to logical names without truncating underscores."""
    prefix = project + "_"
    return {
        name[len(prefix):] if name.startswith(prefix) else "<unexpected>:" + name
        for name in networks
    }

# Image with Python used for node-namespace probes: the smoke image built from deploy/Dockerfile.node.
PROBE_IMAGE = "p2p-ai/node:dev"


def node_probe_cmd(container_id: str, code: str) -> list[str]:
    """Return argv that runs ``code`` with Python inside the node container's network namespace.

    container_id: the node container id from ``docker compose ps -q`` (trusted, from Docker).
    code: fixed probe source from this file (never user input).
    SECURITY: the sidecar drops every capability, cannot gain privileges, has a read-only root
    filesystem and runs as UID 10001, so a probe cannot change the node or its network
    (CIS Docker 5.3, 5.12, 5.25). It is removed when it exits.
    """
    return [ctr(), "run", "--rm", "--network", "container:" + container_id,
            "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--read-only",
            "--user", "10001:10001", "--entrypoint", "python", PROBE_IMAGE, "-c", code]


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--project", default="p2p-ai-p2p-test")
    ap.add_argument("--env-file", default="deploy/.env")
    ap.add_argument("--compose-file", default="docker-compose.yml")
    args = ap.parse_args()
    base = [ctr(), "compose", "-p", args.project, "-f", str(ROOT / args.compose_file)]
    env_file = ROOT / args.env_file
    if env_file.exists():
        base += ["--env-file", str(env_file)]
    base += ["--profile", "p2p-node", "--profile", "direct-ollama"]
    # A missing/stopped container must not be misreported as a successful deny rule.
    # "p2p-node" is checked through the sidecar (see node_probe_cmd), not docker exec.
    required = {
        "gateway": ["sh", "-c", "command -v wget >/dev/null && test -z \"${GATEWAY_OLLAMA_URL:-}\""],
        "web": ["node", "-e", "process.exit(0)"],
        "ingress": ["sh", "-c", "command -v wget >/dev/null"],
        "p2p-node": "import urllib.request",
        "ollama": ["ollama", "list"],
        "p2p-ollama": ["ollama", "list"],
    }
    # Assert actual Docker network membership as well as DNS/socket reachability.
    # This catches an accidentally attached extra network even if current probes pass.
    # The gateway joins provider_control for its node port (8090); gateway_bridge is Redis only.
    expected_networks = {
        "gateway": {"web_control", "gateway_bridge", "provider_control"},
        "web": {"web_control"},
        "ingress": {"web_control", "host_access"},
        "p2p-node": {"provider_control", "provider_backend"},
        "ollama": {"direct_ollama"},
        "p2p-ollama": {"provider_backend"},
    }
    container_ids = {}
    for service, expected in expected_networks.items():
        listed = subprocess.run(base + ["ps", "-q", service], cwd=ROOT,
                                capture_output=True, text=True)
        container_id = listed.stdout.strip().splitlines()
        if listed.returncode != 0 or len(container_id) != 1:
            print(f"FAIL network membership: {service} has no unique running container", file=sys.stderr)
            return 1
        container_ids[service] = container_id[0]
        inspected = subprocess.run(
            [ctr(), "inspect", "--format", "{{json .NetworkSettings.Networks}}", container_id[0]],
            cwd=ROOT, capture_output=True, text=True)
        try:
            raw_networks = json.loads(inspected.stdout) if inspected.returncode == 0 else {}
            actual = canonical_network_names(raw_networks, args.project)
        except (json.JSONDecodeError, TypeError):
            actual = set()
        passed = actual == expected
        print(("PASS " if passed else "FAIL ") +
              f"network membership: {service} expected={sorted(expected)} actual={sorted(actual)}", flush=True)
        if not passed:
            return 1

    def exec_argv(service, command):
        """argv for a probe: docker exec, or the sidecar for the node (command is then Python code)."""
        if service == "p2p-node":
            return node_probe_cmd(container_ids["p2p-node"], command)
        return base + ["exec", "-T", service] + command

    for service, command in required.items():
        running = subprocess.run(base + ["ps", "--status", "running", "-q", service],
                                 cwd=ROOT, capture_output=True, text=True)
        ready = subprocess.run(exec_argv(service, command),
                               cwd=ROOT, capture_output=True, text=True) if running.stdout.strip() else None
        if not running.stdout.strip() or ready is None or ready.returncode != 0:
            print(f"FAIL network isolation preflight: {service} is not running or probe tool is unavailable", file=sys.stderr)
            return 1
    # Wait for the outbound node hello/auth/capabilities flow to finish before
    # evaluating any network policy assertions. A running container is not proof
    # that its session is established. The gateway's node listener reports how many
    # nodes are attached; the smoke test then checks that exactly one is online.
    peer_ready = False
    for _ in range(90):
        result = subprocess.run(
            base + ["exec", "-T", "gateway", "wget", "-q", "-T", "3", "-O", "-", "http://127.0.0.1:8090/health"],
            cwd=ROOT, capture_output=True, text=True)
        try:
            attached = int(json.loads(result.stdout).get("nodes", 0)) if result.returncode == 0 else 0
        except (ValueError, TypeError, AttributeError):
            attached = 0
        if attached > 0:
            peer_ready = True
            break
        time.sleep(1)
    print(("PASS " if peer_ready else "FAIL ") + "network readiness: a node is attached to the gateway's node port", flush=True)
    if not peer_ready:
        detail = (result.stderr or result.stdout).strip()
        if detail:
            print(detail[:500], file=sys.stderr)
        return 1

    # (service, command, should_succeed, label). Commands for "p2p-node" are Python source run
    # in the sidecar; the others are argv run with docker exec in that service's container.
    probes = [
        ("gateway", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://p2p-ollama:11434/api/version"], False, "cannot reach provider Ollama"),
        ("gateway", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://ollama:11434/api/version"], False, "cannot reach legacy direct Ollama"),
        ("p2p-node", "import urllib.request; urllib.request.urlopen('http://ollama:11434/api/version',timeout=2)", False, "cannot bypass provider Ollama to reach legacy Ollama canary"),
        ("web", ["node", "-e", "require('dns').lookup('ollama', e => process.exit(e ? 1 : 0))"], False, "cannot resolve legacy Ollama canary"),
        ("ingress", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://ollama:11434/api/version"], False, "cannot reach legacy Ollama canary"),
        ("web", ["node", "-e", "require('dns').lookup('p2p-ollama', e => process.exit(e ? 1 : 0))"], False, "cannot resolve provider Ollama"),
        ("ingress", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://p2p-ollama:11434/api/version"], False, "cannot reach provider Ollama"),
        ("p2p-node", "import urllib.request; urllib.request.urlopen('http://p2p-ollama:11434/api/version',timeout=3)", True, "can reach provider Ollama"),
        ("web", ["node", "-e", "fetch('http://gateway:8080/health').then(r=>process.exit(r.status===200?0:1)).catch(()=>process.exit(1))"], True, "can reach gateway"),
        ("p2p-node", "import urllib.request; urllib.request.urlopen('http://gateway:8090/health',timeout=3)", True, "can reach the gateway's node port"),
        ("p2p-node", "import socket; socket.create_connection(('web',3000),timeout=2)", False, "cannot reach web"),
        ("p2p-node", "import socket; socket.getaddrinfo('ingress',8080)", False, "cannot resolve ingress"),
        ("web", ["node", "-e", "require('dns').lookup('p2p-node', e => process.exit(e ? 1 : 0))"], False, "cannot resolve the provider node"),
        ("ingress", ["wget", "-q", "-T", "3", "-O", "/dev/null", "http://p2p-node:8081/"], False, "cannot reach the provider node"),
    ]
    failed = 0
    for service, command, should_succeed, label in probes:
        result = subprocess.run(exec_argv(service, command), cwd=ROOT, capture_output=True, text=True)
        passed = (result.returncode == 0) == should_succeed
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
    # (label, url, expected HTTP status). The node protocol must not be reachable from the host:
    # ingress forwards only to the gateway's API port, where /v1/node/* answers 404.
    host_routes = [
        ("gateway ingress", f"http://127.0.0.1:{gateway_port}/health", 200),
        ("web ingress", f"http://127.0.0.1:{web_port}/", 200),
        ("node protocol not served through ingress", f"http://127.0.0.1:{gateway_port}/v1/node/identity", 404),
    ]
    for label, url, want in host_routes:
        try:
            with urllib.request.urlopen(url, timeout=5) as response:
                passed = response.status == want
                detail = response.status
        except urllib.error.HTTPError as exc:
            passed = exc.code == want
            detail = exc.code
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
