# Docker P2P node integration smoke test

## Purpose

Exercise the live request path entirely inside Docker:

    Ollama container → P2P-AI Python node → NodeBridge → Go gateway → API client

Unlike deploy/compose.yml, this profile uses the actual Ollama server and a pulled model, not
the mock Ollama implementation. It disables the gateway's direct/static Ollama node so the smoke
request must be served by the registered P2P node.

## Run

From the repository root:

**Windows 11 (PowerShell):**

    python scripts/p2p.py docker-p2p --model llama3.2:1b

**Linux/macOS (Bash):**

    bash scripts/p2p.sh docker-p2p --model llama3.2:1b

The first run downloads the selected model into a persistent Compose volume. Subsequent runs reuse
it. The command creates deploy/.env if needed, containing local development credentials; this file
is git-ignored. Containers are stopped after the smoke test, but volumes are retained. Add --keep
to leave the stack running.

## What it verifies

1. Ollama starts and the model is pulled and warmed.
2. The Go gateway starts with its direct/static Ollama node disabled.
3. NodeBridge creates or reuses its Ed25519 identity; only its public key is mounted into the node.
4. The Python P2P node connects to NodeBridge, authenticates using the gateway public key, and registers.
5. NodeBridge reports the peer online to the gateway.
6. An authenticated OpenAI-compatible chat request travels gateway → NodeBridge → P2P node → Ollama.
7. The smoke test requires a non-empty model response and verifies unauthenticated requests are rejected.

This test proves a single-node Docker integration path. It does not prove GPU execution, multi-host
networking, sharded model execution, or the other four node-language implementations.

## Related tests

| Command | Purpose |
|---|---|
| python scripts/p2p.py docker-node | Fast CPU-only Docker integration using the test mock Ollama |
| python scripts/p2p.py docker-p2p | Real Ollama container + Go gateway + NodeBridge + Python node |
| python scripts/p2p.py matrix | Host Ollama + Go gateway + Python/TypeScript/Go/Rust/C++ nodes |
| python scripts/p2p.py matrix --gateways all | Full four-gateway × five-node host matrix |

On Linux/macOS, prefix these commands with bash scripts/p2p.sh; on Windows, use python scripts/p2p.py.

## Security and cleanup

- The Compose project is isolated as p2p-ai-p2p-test; it does not reuse the root development stack's
  containers or named volumes.
- The gateway, bridge and node communicate over a private Compose network. Only the gateway and web
  ports are published, bound to loopback. The bridge has no host-published port.
- The bridge private identity is kept in a bridge-only volume. The node receives only the public key.
  The node's own identity is kept in its own data volume.
- Services run non-root, drop Linux capabilities, use no-new-privileges, and use read-only root
  filesystems where their writable data is mounted separately.
- HTTP is used only inside this local development Compose network. Do not expose this stack as a
  public or volunteer-network deployment.
- The default cleanup runs docker compose down without --volumes, preserving the downloaded model
  and development identities. To erase them deliberately, run:

    docker compose -p p2p-ai-p2p-test -f docker-compose.yml --env-file deploy/.env down --volumes

Inspect diagnostics before cleanup with:

    docker compose -p p2p-ai-p2p-test -f docker-compose.yml --env-file deploy/.env logs gateway bridge p2p-node ollama
