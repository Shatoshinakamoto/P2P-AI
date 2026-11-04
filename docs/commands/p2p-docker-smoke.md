# Docker P2P node integration smoke test

## Purpose

Prove both real provider inference paths:

    API client → Go gateway → NodeBridge → P2P-AI Python node → provider-local Ollama
    Web frontend → Go gateway → NodeBridge → P2P-AI Python node → provider-local Ollama

The web path now exercises the actual web server's authenticated HTTP session, CSRF and /api/chat
flow through the fixed-upstream ingress. A real browser/Playwright interaction and shared request
correlation ID across every service remain separate acceptance gates in NEXT_TODO.md.

This test uses a real Ollama container and downloaded model, not the mock Ollama from deploy/compose.yml.
It deliberately starts two separate Ollama services:
- legacy Ollama canary on direct_ollama;
- provider Ollama on provider_backend.

The default gateway has no network membership in either Ollama network and has GATEWAY_OLLAMA_URL empty.
The P2P request must therefore be executed by the registered provider node.

## Run

From the repository root:

**Windows 11 (PowerShell):**

    python scripts/p2p.py docker-p2p --model llama3.2:1b

**Linux/macOS (Bash):**

    bash scripts/p2p.sh docker-p2p --model llama3.2:1b

The runner creates a random Compose project, unique networks/volumes, and fresh per-run gateway credentials
in a temporary secret file. It asks Docker to allocate ephemeral loopback-only ingress ports and discovers
the assigned ports after startup. The runner does not read or reuse deploy/.env.

By default it removes only that run's containers, networks, volumes and secret file. The model is downloaded
again on the next run. Add --keep to retain the isolated stack and its temporary env file for diagnostics.
The runner prints the project and env-file path when --keep is used. On Windows, restrictive ACL behavior
for the temporary secret file still requires a runtime verification.

## What it verifies

1. Both the legacy canary and provider Ollama are running and healthy.
2. The Go gateway is configured with GATEWAY_OLLAMA_URL empty and is not attached to either Ollama network.
3. The provider model is pulled and warmed only on provider-local Ollama.
4. NodeBridge creates its Ed25519 identity; its private key remains in the bridge-only volume and only the
   public key is mounted into the node.
5. The Python node initiates its outbound connection to NodeBridge, authenticates, registers, and becomes
   online before network assertions begin.
6. Inspect actual Docker network membership and require the exact expected network set for gateway, bridge, web, ingress, node, legacy canary and provider Ollama; any extra network attachment fails the test.
7. Gateway, NodeBridge, web, ingress and the node cannot reach the legacy Ollama canary. Gateway, bridge,
   web and ingress cannot reach provider Ollama. Only the provider node can reach its provider Ollama.
15. Web can reach gateway; gateway can reach NodeBridge; node can reach NodeBridge. Node cannot bypass the
   bridge to reach gateway; web and ingress cannot reach NodeBridge; bridge cannot reach web.
8. An authenticated OpenAI-compatible chat request travels gateway → NodeBridge → P2P node → provider Ollama
   and returns non-empty content. Unauthenticated requests are rejected. The temporary user API key is
   revoked in a finally block and a follow-up request with that key must be rejected.
9. The fixed-upstream ingress exposes only loopback host ports for gateway and web.
10. The existing gateway/web smoke runs against the same base-only Compose project: web admin login, session cookies, CSRF rejection, model listing, web `/api/chat` through the P2P node, gateway restart persistence, post-restart web chat, and temporary key revocation.
11. During both node-offline and provider-Ollama-offline tests, the same authenticated web smoke must observe gateway and web inference fail with HTTP 5xx; the frontend must not synthesize a response or use a direct Ollama fallback.
12. The network checker runs again after gateway restart/recovery to prove the node re-registers and both Ollama routes remain blocked.
13. Stop the only P2P node; the gateway must return 5xx rather than falling back to either Ollama or a simulated response. Restore the node and verify peer/network recovery.
14. Keep the node online but stop provider Ollama; inference must again fail with 5xx. Restore Ollama and the node, recheck isolation and require a successful recovery inference.

The web smoke uses the actual web server's authenticated HTTP/session/CSRF API. Negative outage checks currently accept the 5xx class; stable error-code assertions and a real browser UI test remain open. Streaming/cancellation, per-request node execution attribution, all five node-language containers, GPU inference, multi-host operation, and sharded model execution remain separate gates. Those are separate acceptance gates in NEXT_TODO.md.

## Related tests

| Command | Purpose |
|---|---|
| python scripts/p2p.py docker-node | Fast CPU-only Docker component integration using test mock Ollama |
| python scripts/p2p.py docker-p2p | Real provider Ollama + Go gateway + NodeBridge + Python node with network-isolation canary |
| python scripts/p2p.py matrix | Host Ollama + Go gateway + Python/TypeScript/Go/Rust/C++ nodes |
| python scripts/p2p.py matrix --gateways all | Full four-gateway × five-node host matrix |

On Linux/macOS, prefix these commands with bash scripts/p2p.sh; on Windows, use python scripts/p2p.py.

## Security boundaries

- web and ingress use web_control; gateway and bridge use gateway_bridge; bridge and node use provider_control.
- Only the node and provider Ollama are long-running members of provider_backend. Model-init joins temporarily.
- The legacy canary is isolated on direct_ollama. The gateway is not attached to this network unless the explicit
  legacy-only docker-compose.direct.yml overlay is supplied. Never use that overlay in P2P tests or provider deployments.
- Only the one-shot model-init containers receive model_egress. The fixed-upstream ingress is the only service
  attached to host_access and the only service publishing gateway/web ports, bound to 127.0.0.1.
- The bridge private identity is kept in a bridge-only volume. The node receives only the public key. The node's
  own identity uses its own volume.
- Containers use non-root users, drop capabilities, enable no-new-privileges and use read-only root filesystems
  where their writable state is mounted separately.
- The test uses plaintext HTTP only inside an isolated local development Compose network. It is not a public
  volunteer-network deployment configuration.

## Diagnostics and cleanup

Default cleanup removes the random test project and its volumes. With --keep, use the exact project name and
temporary env-file path printed by the runner:

    docker compose -p <printed-project> -f docker-compose.yml --env-file <printed-env-file> --profile p2p-node --profile direct-ollama --profile p2p-test logs
    docker compose -p <printed-project> -f docker-compose.yml --env-file <printed-env-file> --profile p2p-node --profile direct-ollama --profile p2p-test down --volumes --remove-orphans

Never substitute another project's env file or use a broad docker volume prune for test cleanup.
