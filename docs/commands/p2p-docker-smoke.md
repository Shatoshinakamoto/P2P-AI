# Docker P2P node integration smoke test

## Purpose

Exercise the live request path entirely inside Docker:

    Browser/API client → fixed-upstream ingress → web or Go gateway → NodeBridge → P2P-AI Python node → provider-local Ollama container

Unlike deploy/compose.yml, this profile uses the actual Ollama server and a pulled model, not
the mock Ollama implementation. It disables the gateway's direct/static Ollama node so the smoke
request must be served by the registered P2P node.

## Run

From the repository root:

**Windows 11 (PowerShell):**

    python scripts/p2p.py docker-p2p --model llama3.2:1b

**Linux/macOS (Bash):**

    bash scripts/p2p.sh docker-p2p --model llama3.2:1b

The runner creates a unique Compose project and fresh per-run credentials in a temporary secret file,
then asks Docker to allocate loopback-only ephemeral host ports. It discovers the assigned ports after
startup. By default, the test removes only its own containers, networks, volumes and secret file; this
means the model is downloaded again on a fresh run. Add --keep to retain that isolated stack and its
private temporary env file for inspection. Model-cache reuse across separate ephemeral runs is a future
runner option. Do not share this test env file or identity volume with another environment.

## What it verifies

1. The isolated `p2p-ollama` provider container starts and the model is pulled and warmed.
2. The Go gateway starts with its direct/static Ollama node disabled and cannot reach `provider_backend` at the Docker network layer.
3. NodeBridge creates or reuses its Ed25519 identity; only its public key is mounted into the node.
4. The Python P2P node connects to NodeBridge over `provider_control`, authenticates using the gateway public key, and registers. The node alone can reach Ollama over `provider_backend`.
5. NodeBridge reports the peer online to the gateway.
6. An authenticated OpenAI-compatible chat request travels gateway → NodeBridge → P2P node → Ollama. Gateway and bridge do not share a network with provider Ollama.
7. The smoke test requires a non-empty model response and verifies unauthenticated requests are rejected.
8. The fixed-upstream ingress publishes the web/gateway host ports while remaining unable to resolve or connect to provider Ollama.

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
- The gateway, bridge and node communicate over segmented private Compose networks. Web/gateway/ingress share internal `web_control`; gateway/bridge share internal `gateway_bridge`; bridge/node share internal `provider_control`; only the node and provider Ollama share `provider_backend` as long-running services; model-init joins temporarily. The legacy direct Ollama service is isolated on `direct_ollama` and is not started in the P2P test. One-shot model initialization alone receives `model_egress` for pulling model artifacts. A small fixed-upstream ingress proxy is the only service on the non-internal `host_access` network and publishes the gateway/web loopback ports. Only the ingress proxy publishes gateway/web ports, bound to loopback. Gateway and web containers have no host-published ports. The bridge has no host-published port. The bridge can reach the gateway on `gateway_bridge` and the node on `provider_control`, but cannot reach web or Ollama.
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

    docker compose -p p2p-ai-p2p-test -f docker-compose.yml --env-file deploy/.env --profile p2p-node logs gateway web bridge p2p-node p2p-ollama ingress
