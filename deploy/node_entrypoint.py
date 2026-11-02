"""Container entrypoint for the Python node: builds a NODE-SPEC config from environment and execs the node.

Required env: P2P_NODE_GATEWAY_URL (the bridge), P2P_NODE_GATEWAY_ID, P2P_NODE_GATEWAY_PUBKEY_FILE, P2P_NODE_MODELS.
Optional env: P2P_NODE_NAME, P2P_NODE_OLLAMA_URL, P2P_NODE_HEARTBEAT_S. Fails closed (exit 2) when anything is missing;
the node's own validation rejects malformed keys/URLs. Hardware is declared CPU-only: no GPU is advertised.
"""
import json
import os
import sys

from p2pnode.__main__ import main as node_main


def need(name: str) -> str:
    v = os.environ.get(name, "").strip()
    if not v:
        print(f"{name} is required", file=sys.stderr)
        sys.exit(2)
    return v


def main() -> int:
    with open(need("P2P_NODE_GATEWAY_PUBKEY_FILE"), encoding="ascii") as f:
        pub = f.read().strip()
    models = [m.strip() for m in need("P2P_NODE_MODELS").split(",") if m.strip()]
    cfg = {
        "node_name": os.environ.get("P2P_NODE_NAME", "compose-node"),
        "gateway_url": need("P2P_NODE_GATEWAY_URL"),
        "gateway_id": need("P2P_NODE_GATEWAY_ID"),
        "gateway_public_key_hex": pub,
        "identity_key_file": "/data/node.key",
        "ollama_url": os.environ.get("P2P_NODE_OLLAMA_URL", "http://mock-ollama:11434"),
        "allowed_models": models,
        "allow_pull": False,
        "heartbeat_interval_s": float(os.environ.get("P2P_NODE_HEARTBEAT_S", "1")),
        "status_listen": "127.0.0.1:8081",
        "hardware": {"cpu_cores": 2, "ram_gb": 4, "gpus": []},
    }
    path = "/data/node.json"
    with open(path, "w", encoding="utf-8") as f:
        json.dump(cfg, f)
    return node_main(["--config", path])


if __name__ == "__main__":
    sys.exit(main())
