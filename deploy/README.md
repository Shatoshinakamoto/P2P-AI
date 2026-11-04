# Containerized dev/integration stack

Reproducible **development/integration** deployment of the existing components: Go gateway (`P2P-AI-Gateways/Go`),
NodeBridge (`P2P-AI-Gateways/NodeBridge`), Python node (`P2P-AI-Nodes/Python`) and a **test-only mock Ollama**
(reuses `P2P-AI-Nodes/Python/tests/mocks.py`). It is *not* a public/volunteer-network deployment and has **no GPU support**:
the node advertises CPU only, and the mock proves API wiring, not model quality or hardware inference.

```mermaid
flowchart LR
  C[client / smoke] -->|HTTP :8080 loopback| G[gateway]
  G -->|HMAC /n/peer/api/chat| B[bridge]
  N[node] -->|NODE-SPEC, outbound| B
  N --> O[mock-ollama]
  K[bridge-keygen] -. public key only .-> N
```

## Use
```
python deploy/generate_env.py                      # random secrets -> deploy/.env (0600, git-ignored)
docker compose -f deploy/compose.yml up --build --wait
docker compose -f deploy/compose.yml --profile test run --rm smoke
docker compose -f deploy/compose.yml --profile test down --volumes
```
Gateway is published on `127.0.0.1:8080` only; use the admin key from `deploy/.env` against `/v1/status`, `/v1/admin/keys`.

## Configuration
| Variable | Required | Purpose |
|---|---|---|
| `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY` | yes (no default; compose fails if empty) | gateway admin, bridge enrollment, HMAC signing; services additionally reject values < 16 chars |
| `P2P_MODEL` | no (`mock-model:1b`) | model advertised by mock Ollama and allowed on the node |

## Security
- Fail closed: missing secrets abort `compose config/up` (`${VAR:?}`); gateway/bridge/node validate their own config.
- Secrets only via environment; images contain none. Containers run non-root (UID 10001), `cap_drop: ALL`, `no-new-privileges`, read-only rootfs.
- Bridge private key lives in a bridge-only volume; the node mounts only the public key (read-only).
- **INSECURE - DEV ONLY:** plaintext HTTP between containers (`GATEWAY_ALLOW_INSECURE_HTTP=true`), required by the gateway for a non-loopback bind. Use TLS (`docs/TLS.md`) for anything beyond local development.

## Limitations / troubleshooting
- No GPU/CUDA/ROCm or real model in this mock-only stack. For a real Ollama-in-Docker P2P test, use the root Compose profile documented in [docs/commands/p2p-docker-smoke.md](../docs/commands/p2p-docker-smoke.md).
- Base images are pinned by digest, and the Python images install only the hash-pinned locks in `deploy/requirements/` (no test packages). CI scans every built image with trivy. See `docs/features/ci-security-scanning.md` and `docs/files/deploy-requirements.md`.
- Stack not healthy: `docker compose -f deploy/compose.yml logs <service>`. "required variable ... missing": run `generate_env.py`.

## CI
`.github/workflows/ci-cd.yml` job `component-stack` asserts fail-closed behaviour, builds the stack, runs `smoke`, and tears down.
The same workflow runs the per-language unit/integration suites (Go, Rust, C++, TypeScript, Python incl. NodeBridge). The legacy root
`docker-compose.yml` (web/Postgres stack) is separate and untouched.

## Node overload threshold
`P2P_NODE_MAX_CPU_UTIL_PCT` (default in this stack: `100`, allowed 1-100) sets the node's CPU overload threshold. The node measures load as 1-minute loadavg / CPU count, so on a host that just built the images (CI runners) the normal 95% default would refuse jobs. Use a lower value to exercise the overload policy. Production nodes should keep the default.


## Verify the node-to-Ollama path

This stack is intentionally the fast, deterministic Docker integration test: Go gateway + NodeBridge +
Python reference node + test-only mock Ollama. It verifies the worker registration and routing boundary,
but does not run a real model or test every node language.

From the repository root, Windows 11 developers can run:

```powershell
python scripts/p2p.py docker-node
```

Linux/macOS developers can run:

```bash
bash scripts/p2p.sh docker-node
```

For a live model and all maintained worker implementations, install/start Ollama on the host, pull a
model, then run:

```text
ollama pull granite4:3b
# Windows: python scripts/p2p.py matrix --model granite4:3b
# Linux/macOS: bash scripts/p2p.sh matrix --model granite4:3b
```

The live matrix keeps the Go gateway fixed by default and exercises Python, TypeScript, Go, Rust and C++
nodes through NodeBridge against the host Ollama service. Use `python scripts/p2p.py matrix --gateways all` on Windows or `bash scripts/p2p.sh matrix --gateways all` on Linux/macOS to test all four gateway implementations as well.
See [scripts/README.md](../scripts/README.md) for setup, prerequisites, log handling and test boundaries.


## Real Ollama Docker integration

This deploy/ stack remains the fast mock-based CI/reference stack. The separate root Compose profile
`p2p-node` runs the real Ollama container, Go gateway, NodeBridge and Python P2P node; the gateway's
direct/static Ollama node is disabled during that test so inference must pass through the P2P worker.

Windows 11: `python scripts/p2p.py docker-p2p --model llama3.2:1b`

Linux/macOS: `bash scripts/p2p.sh docker-p2p --model llama3.2:1b`

See [the Docker P2P smoke guide](../docs/commands/p2p-docker-smoke.md) for what is tested and what is not.
