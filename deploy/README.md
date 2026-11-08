# Containerized dev/integration stack

Reproducible **development/integration** deployment of the existing components: the Go gateway (`P2P-AI-Gateways/Go`)
with its built-in node attachment, one P2P node (`P2P-AI-Nodes/<language>`, picked with `NODE_LANG`) and a
**test-only mock Ollama** (reuses `P2P-AI-Nodes/Python/tests/mocks.py`). It is *not* a public/volunteer-network deployment
and has **no GPU support**: the node advertises CPU only, and the mock proves API wiring, not model quality or hardware
inference. For the real-Ollama stack see the root `docker-compose.yml` and `docs/configuration/docker-compose.md`; for a
machine that only supplies compute to a remote gateway see `deploy/peer-node/` (one command: `deploy/peer-node/setup.sh`,
`docs/commands/peer-node-setup.md`) and `docs/configuration/peer-node-compose.md`; for the gateway those nodes attach to see
`deploy/gateway/compose.yml` and `docs/configuration/gateway-compose.md`; for the two-container sharded inference test
(gateway-signed plan, head and tail stages, real model) see `deploy/sharded/` and `docs/commands/p2p-docker-sharded.md`.

```mermaid
flowchart LR
  C[client / smoke] -->|HTTP :8080 loopback| G[gateway]
  N[node] -->|NODE-SPEC, outbound to :8090| G
  G -. public key only, gateway_pub volume .-> N
  N --> O[mock-ollama]
```

Until 2026-11-07 this stack also ran a `bridge` (NodeBridge) and a `bridge-keygen` container. The Go gateway now accepts
nodes on its own node port (`GATEWAY_NODE_LISTEN`, 8090), signs jobs with its own Ed25519 key and writes the public half
to the `gateway_pub` volume, so both containers are gone.

## Use
```
python deploy/generate_env.py                      # random secrets -> deploy/.env (0600, git-ignored)
docker compose -f deploy/compose.yml --env-file deploy/.env up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile test run --rm smoke
docker compose -f deploy/compose.yml --env-file deploy/.env --profile test down --volumes
```
With node approval: `GATEWAY_NODE_REQUIRE_APPROVAL=true` in front of both the `up` and the `run` command.
Another node language: `NODE_LANG=go docker compose -f deploy/compose.yml --env-file deploy/.env up --build --wait`
(`python` default, `go`, `rust`, `typescript`, `cpp`). `python scripts/p2p.py docker-node` runs the same steps.

The gateway API is published on `127.0.0.1:8080` only; use the admin key from `deploy/.env` against `/v1/status`,
`/v1/admin/keys`. The node port 8090 is not published; check attached nodes with
`docker compose -f deploy/compose.yml --env-file deploy/.env exec gateway wget -q -O - http://127.0.0.1:8090/health`.

## Configuration
| Variable | Required | Purpose |
|---|---|---|
| `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY` | yes (no default; compose fails if empty) | Gateway admin key, node enrollment token (the node presents it on `hello`), HMAC signing key. Each is at least 16 characters; the gateway and the node entrypoint reject shorter values. |
| `P2P_MODEL` | no (`mock-model:1b`) | Model advertised by mock Ollama and served by the node. |
| `NODE_LANG` | no (`python`) | Node image: `deploy/Dockerfile.node.<lang>`. |
| `P2P_NODE_MAX_CPU_UTIL_PCT` | no (`100` here) | See [Node overload threshold](#node-overload-threshold). |
| `P2P_NODE_MAX_RAM_UTIL_PCT` | no (`100` here) | Same for host RAM use; see [Node overload threshold](#node-overload-threshold). |
| `P2P_NODE_RAM_GB` | no (`4` here) | RAM the node advertises for models. The node container itself is limited to 512 MiB, and the gateway sizes a model against 80% of a CPU node's RAM (a 1b model needs 1.6 GB), so the node must not report its own limit. 4 fits the mock's `mock-model:1b`; raise it with `P2P_MODEL` for larger names. |
| `GATEWAY_NODE_REQUIRE_APPROVAL` | no (`false`) | `true` turns on node approval in the gateway and tells the smoke to test it: the new node must get no work (503), is approved with small limits, must be routed with those limits rather than its claim, answers a chat, and is revoked. Approvals are kept in memory in this stack. See `docs/features/node-approval.md`. |

Node variables (`P2P_NODE_*`) are read by `deploy/node-native-entrypoint.sh`, documented in `docs/commands/node-entrypoint.md`.

## Security
- Fail closed: missing secrets abort `compose config/up` (`${VAR:?}`); the gateway and the node entrypoint validate their own config and exit before serving.
- Secrets only via environment; images contain none. Containers run non-root (UID 10001), `cap_drop: ALL`, `no-new-privileges`, read-only rootfs. The gateway needs no added capability.
- The gateway's node-signing key is created owner-only on the gateway-only `gateway_data` volume; the node mounts only the public key (`gateway_pub`, read-only at `/keys`). The node keeps its own identity key on its own `node_data` volume.
- The node verifies every job's Ed25519 signature, gateway id, expiry and one-time nonce before running it (NODE-SPEC section 6).
- `GATEWAY_ALLOW_PRIVATE_NODES=false`: no HTTP-registered node may point the gateway at a private address (SSRF, CWE-918). Attached nodes are never called back.
- **INSECURE - DEV ONLY:** plaintext HTTP between containers (`GATEWAY_ALLOW_INSECURE_HTTP=true`), required by the gateway for a non-loopback bind, and the enrollment token passed to the node as an environment value (the entrypoint moves it to an owner-only tmpfs file and removes it from the node's environment, but `docker inspect` still shows it). Use TLS (`P2P-AI-Gateways/docs/TLS.md`) and a token file for anything beyond local development.

## Verification
On 2026-11-07 this stack passed its smoke (9/9: gateway health, exactly one attached node, model advertised, unauthenticated and wrong-key requests refused, completion routed gateway -> node -> Ollama, key revocation) with each of the five node images on Windows 11 / Docker Desktop. That run used its own project name and left out the `127.0.0.1:8080` host port, which another local stack was using; the smoke reaches the gateway over the Compose network.

On 2026-11-08 (commit `ca0e152`, same machine and method) the smoke, now with the hardware check, passed 11/11 with each of the five node images, and 16/16 with each image when `GATEWAY_NODE_REQUIRE_APPROVAL=true` (the node gets no work before approval, is approved with small limits, is routed with those limits instead of its claim, answers a chat, and leaves routing when the approval is revoked).

## Limitations / troubleshooting
- No GPU/CUDA/ROCm, no real model; real Ollama is covered by the root stack (`scripts/p2p.py docker-p2p`).
- Base images are pinned by digest, and the Python images install only the hash-pinned locks in `deploy/requirements/` (no test packages). CI scans every built image with trivy. See `docs/features/ci-security-scanning.md` and `docs/files/deploy-requirements.md`.
- Stack not healthy: `docker compose -f deploy/compose.yml logs <service>`. "required variable ... missing": run `generate_env.py`.
- Smoke reports the node missing: check `logs node` for an exit code 2 (a bad `P2P_NODE_*` value, named in the message) and `logs gateway` for `hello refused`.

## CI
`.github/workflows/ci-cd.yml` job `component-stack` asserts fail-closed behaviour, builds the stack, runs `smoke`, and tears down.
The same workflow runs the per-language unit/integration suites (Go, Rust, C++, TypeScript, Python incl. NodeBridge, which is
kept for the Python, TypeScript and Rust gateways). GitHub Actions minutes are used up since 2026-11-02, so these runs happen
by hand on a maintainer's Docker host for now.

`Dockerfile.bridge`, `bridge_keygen.py` and `requirements/bridge.*` stay for the NodeBridge image used with the other
gateways; no Compose file in this repository starts them.

## Node overload threshold
`P2P_NODE_MAX_CPU_UTIL_PCT` (default in this stack: `100`, allowed 1-100) sets the node's CPU overload threshold. The node measures load as 1-minute loadavg / CPU count, so on a host that just built the images (CI runners) the normal 95% default would refuse jobs. Use a lower value to exercise the overload policy. Production nodes should keep the default.
`P2P_NODE_MAX_RAM_UTIL_PCT` (default in this stack: `100`) does the same for host RAM use: above it the node refuses new model loads and jobs. Production nodes keep the node default of 95.
