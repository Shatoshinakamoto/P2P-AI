#!/usr/bin/env python3
import argparse
import base64
import binascii
import json
import os
import secrets
from pathlib import Path

from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ed25519


def signing_seed(raw: str) -> bytes:
    raw = raw.strip()
    if len(raw) == 64 and all(c in "0123456789abcdefABCDEF" for c in raw):
        return bytes.fromhex(raw)
    pad = "=" * ((4 - len(raw) % 4) % 4)
    return base64.urlsafe_b64decode(raw + pad)


def load_signing_key() -> str:
    if os.environ.get("GATEWAY_SIGNING_KEY"):
        return os.environ["GATEWAY_SIGNING_KEY"]
    here = Path(__file__).resolve().parent
    for candidate in (Path(".env"), here / ".env", here / ".." / ".env", Path("../.env")):
        try:
            for line in candidate.read_text(encoding="utf-8").splitlines():
                key, _, value = line.partition("=")
                if key.strip() == "GATEWAY_SIGNING_KEY" and value.strip():
                    return value.strip()
        except OSError:
            continue
    return ""


def main() -> int:
    p = argparse.ArgumentParser()
    p.add_argument("--signing-key", default=load_signing_key())
    p.add_argument("--gateway-id", default=os.environ.get("GATEWAY_ID", "gw-1"))
    p.add_argument("--gateway-url", default=os.environ.get("GATEWAY_URL", "http://gateway:8080"))
    p.add_argument("--ollama-url", default=os.environ.get("OLLAMA_URL", "http://p2p-ollama:11434"))
    p.add_argument("--node-name", default=os.environ.get("P2P_NODE_NAME", "compose-node"))
    p.add_argument("--config-out", default=os.environ.get("P2P_NODE_CONFIG", "deploy/node-config.json"))
    p.add_argument("--identity-key-out", default=os.environ.get("P2P_NODE_IDENTITY_KEY", "deploy/node-identity.key"))
    p.add_argument("--force", action="store_true")
    args = p.parse_args()
    if not args.signing_key:
        raise SystemExit("set GATEWAY_SIGNING_KEY before generating node config")
    seed = signing_seed(args.signing_key)
    signing_private = ed25519.Ed25519PrivateKey.from_private_bytes(seed)
    signing_public = signing_private.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    identity_seed = secrets.token_bytes(32)
    cfg_path = Path(args.config_out)
    key_path = Path(args.identity_key_out)
    cfg_path.parent.mkdir(parents=True, exist_ok=True)
    key_path.parent.mkdir(parents=True, exist_ok=True)
    if not args.force and (cfg_path.exists() or key_path.exists()):
        raise SystemExit(f"refusing to overwrite existing config ({cfg_path})")
    key_path.write_text(binascii.hexlify(identity_seed).decode("ascii") + "\n", encoding="ascii")
    key_path.chmod(0o600)
    config = {
        "node_name": args.node_name,
        "gateway_url": args.gateway_url,
        "gateway_id": args.gateway_id,
        "gateway_public_key_hex": signing_public.hex(),
        "identity_key_file": "/data/node-identity.key",
        "ollama_url": args.ollama_url,
        "mode": "PUBLIC",
        "max_loaded_models": int(os.environ.get("P2P_MAX_LOADED_MODELS", "2")),
        "allowed_models": [],
        "allow_pull": os.environ.get("P2P_ALLOW_PULL", "false").lower() == "true",
        "hardware": {"cpu_cores": 0, "ram_gb": 0, "gpus": []},
    }
    cfg_path.write_text(json.dumps(config, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {cfg_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
