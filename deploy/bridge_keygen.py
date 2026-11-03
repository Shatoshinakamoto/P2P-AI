"""Init step: create the bridge Ed25519 identity and publish ONLY its public key for nodes.

Inputs: BRIDGE_KEY_FILE (private key, bridge-only volume), PUBKEY_OUT (public key hex, shared with nodes).
Security: private key is written 0600 by Identity.load_or_create (CWE-312); nodes never mount the private key.
"""
import os
import sys

from p2p_nodebridge.bridge import Identity


def main() -> int:
    key_file = os.environ.get("BRIDGE_KEY_FILE", "")
    out = os.environ.get("PUBKEY_OUT", "")
    if not key_file or not out:
        print("BRIDGE_KEY_FILE and PUBKEY_OUT are required", file=sys.stderr)
        return 2
    pub = Identity.load_or_create(key_file).public.hex()
    with open(out, "w", encoding="ascii") as f:
        f.write(pub)
    print("gateway_public_key_hex=" + pub)
    return 0


if __name__ == "__main__":
    sys.exit(main())
