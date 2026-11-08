# Docker P2P node integration smoke test (`scripts/p2p.py docker-p2p`)

## Purpose

Prove both real provider inference paths:

    API client → Go gateway (node port 8090) → P2P-AI node → provider-local Ollama
    Web frontend → Go gateway (node port 8090) → P2P-AI node → provider-local Ollama

The node can be any of the five implementations (`--node-lang`). It attaches to the gateway's own node
port with the enrollment token; there is no bridge container (2026-11-07).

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
    python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang go

**Linux/macOS (Bash):**

    bash scripts/p2p.sh docker-p2p --model llama3.2:1b --node-lang rust

### Options

| Option | Type | Default | Allowed values | What it does |
|---|---|---|---|---|
| `--model` | Ollama tag | `llama3.2:1b` | `[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}` | Model downloaded into the provider Ollama and served by the node. Anything else exits 2 before Docker runs. |
| `--node-lang` | string | `python` | `python`, `go`, `rust`, `typescript`, `cpp` | Node image to build (`deploy/Dockerfile.node.<lang>`). Allow-listed because it becomes part of a Dockerfile path. |
| `--keep` | flag | off | | Leave the stack, its volumes and the private env file in place for inspection. |
| `--report` | file path | none | a file in an existing directory, not a symbolic link | Write a JSON test report (commit, host, Docker, model digest, every step), secrets redacted. See [p2p-test-report.md](p2p-test-report.md). |
| `--logs` | directory path | none | a directory, not a symbolic link | Save every container log of the run to `DIR/<project>.log` before cleanup, secrets redacted, owner-only. See [p2p-test-report.md](p2p-test-report.md). |

Exit code: 0 when every stage passes; otherwise the exit code of the first failing step (2 for a bad option,
or for a passing run whose `--report` could not be written).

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
4. The gateway creates its Ed25519 node-signing key on its own volume and writes only the public key to the
   `gateway_pub` volume, which the node mounts read-only.
5. The node calls the gateway's node port with the enrollment token, proves its identity key, and is
   attached before network assertions begin (the gateway's node-port `/health` reports it).
6. Inspect actual Docker network membership and require the exact expected network set for gateway, web, ingress, node, legacy canary and provider Ollama; any extra network attachment fails the test.
7. Gateway, web, ingress and the node cannot reach the legacy Ollama canary. Gateway, web and ingress cannot
   reach provider Ollama. Only the provider node can reach its provider Ollama.
8. Web can reach the gateway API; the node can reach the gateway's node port but cannot reach web or resolve
   ingress; web and ingress cannot reach the node. Node probes run in a throw-away sidecar container that
   joins the node's network namespace (no capabilities, read-only, unprivileged), because the Go, Rust and C++
   images have no Python.
9. An authenticated OpenAI-compatible chat request travels gateway → P2P node → provider Ollama
   and returns non-empty content. Unauthenticated requests are rejected. The temporary user API key is
   revoked in a finally block and a follow-up request with that key must be rejected.
   With the same key (2026-11-08) the smoke also checks the catalog and API routes: `/v1/models` and
   `/api/ps` list the routed model, `/api/show` answers without the modelfile, `/v1/completions` returns
   text through the node, `/v1/embeddings` returns vectors or the clear 503 for attached-only models,
   a user key gets 403 on `/api/pull`, and a key limited to another model neither lists nor calls it
   (404). See [features/gateway-api-routes.md](../features/gateway-api-routes.md).
10. The fixed-upstream ingress exposes only loopback host ports for gateway and web, and the node protocol is
    not reachable through it (`/v1/node/identity` on the API port answers 404).
11. The existing gateway/web smoke runs against the same base-only Compose project: web admin login, session cookies, CSRF rejection, model listing, web `/api/chat` through the P2P node, gateway restart persistence, post-restart web chat, and temporary key revocation.
12. During both node-offline and provider-Ollama-offline tests, the same authenticated web smoke must observe gateway and web inference fail with HTTP 5xx; the frontend must not synthesize a response or use a direct Ollama fallback.
13. The network checker runs again after gateway restart/recovery to prove the node re-registers and both Ollama routes remain blocked.
14. Stop the only P2P node; the gateway must return 5xx rather than falling back to either Ollama or a simulated response. Restore the node and verify peer/network recovery.
15. Keep the node online but stop provider Ollama; inference must again fail with 5xx. Restore Ollama and the node, recheck isolation and require a successful recovery inference.

The web smoke uses the actual web server's authenticated HTTP/session/CSRF API. Negative outage checks currently accept the 5xx class; stable error-code assertions and a real browser UI test remain open. Streaming/cancellation, per-request node execution attribution, GPU inference, multi-host operation, and sharded model execution remain separate gates. Those are separate acceptance gates in NEXT_TODO.md.

## Related tests

| Command | Purpose |
|---|---|
| python scripts/p2p.py docker-node | Fast CPU-only Docker component integration (deploy/compose.yml) using test mock Ollama |
| python scripts/p2p.py docker-p2p [--node-lang L] | Real provider Ollama + Go gateway + node of language L with network-isolation canary |
| python scripts/p2p.py matrix | Host Ollama + Go gateway + Python/TypeScript/Go/Rust/C++ nodes |
| python scripts/p2p.py matrix --gateways all | Full four-gateway × five-node host matrix |

On Linux/macOS, prefix these commands with bash scripts/p2p.sh; on Windows, use python scripts/p2p.py.

## Security boundaries

- web and ingress use web_control; gateway and node use provider_control (the gateway's node port 8090 is never
  published to the host); gateway_bridge carries only Redis.
- Only the node and provider Ollama are long-running members of provider_backend. Model-init joins temporarily.
- The legacy canary is isolated on direct_ollama. The gateway is not attached to this network unless the explicit
  legacy-only docker-compose.direct.yml overlay is supplied. Never use that overlay in P2P tests or provider deployments.
- Only the one-shot model-init containers receive model_egress. The fixed-upstream ingress is the only service
  attached to host_access and the only service publishing gateway/web ports, bound to 127.0.0.1.
- The gateway's node-signing key stays on the gateway-only `gateway_data` volume. The node receives only the
  public key. The enrollment token reaches the node as an environment value (dev only) and is moved into an
  owner-only tmpfs file before the node starts. The node's own identity uses its own volume.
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
