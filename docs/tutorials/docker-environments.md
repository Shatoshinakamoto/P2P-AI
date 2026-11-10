# Docker environments: every layout, how to start it, how to test it

**Audience:** contributors and operators who want to run any Docker configuration of P2P-AI.
Requires Docker with Compose v2.17+. Run commands from the repository root unless a step says otherwise. Windows: Docker
Desktop with the WSL 2 backend; use PowerShell for `.ps1` and `python` instead of `python3`.

## 1. Overview and map

There are **nine** layouts. Pick by what you want to see:

| # | Layout | Files | Real model? | Use it to | Section |
|---|---|---|---|---|---|
| 1 | Component dev stack | `deploy/compose.yml` | no (mock Ollama) | fast wiring checks, any of 5 node languages | 3 |
| 2 | Root stack with real Ollama (P2P layout) | `docker-compose.yml` profile `p2p-node` | yes | the dev stack: gateway, node, Ollama, web, ingress | 4 |
| 3 | Legacy direct-Ollama overlay | `docker-compose.direct.yml`, profile `direct-ollama` | yes | compatibility only, not the P2P path | 4.4 |
| 4 | Peer node (compute supplier) | `deploy/peer-node/compose.yml` | yes | lend a machine to a remote gateway | 5 |
| 5 | Peer gateway (network operator) | `deploy/gateway/compose.yml` | no model here | run a public/private gateway with TLS | 6 |
| 6 | Everything bundle (single host, local HTTPS) | `deploy/everything/` + root stack | yes | one-machine service with a local certificate | 7 |
| 7 | Sandbox runner and dev-core OS images | profile `sandbox` | n/a | run signed code jobs on Debian 12, UBI 9 or Ubuntu 26.04 | 8 |
| 8 | Test layouts: multi, negative, restart, federation, sharded | `deploy/compose.*.yml`, `deploy/sharded/` | mock, sharded: real | prove routing, attack refusal, restarts, federation, layer sharding | 9 |
| 9 | Optional services: Redis (`cache`), PostgreSQL (`postgres`), GPU overlay | profiles / overlay | | replicas, shared state, GPU for Ollama | 10 |

```mermaid
flowchart LR
  C[client / web] -->|HTTPS 8080| G[gateway]
  N[node: go python rust typescript cpp] -->|outbound 8090| G
  N --> O[(Ollama, internal network only)]
  N -. optional unix socket .-> S[sandbox runner: base / debian12 / ubi9 / ubuntu2604]
```

The node always calls out to the gateway; the gateway never calls a node. Ollama sits on an internal network with no
route to the internet and no host port.

## 2. Prerequisites and conventions

* Secrets: for `deploy/compose.yml` and the everything bundle, `python deploy/generate_env.py` writes random values to a
  git-ignored `deploy/.env` (mode 0600) and refuses to overwrite an existing file. The root `docker-compose.yml` reads
  the three gateway secrets from your environment instead (section 4.2). Never commit it, never paste it.
* Project names: each test layout uses its own Compose project name and ephemeral ports, so test runs do not collide with
  your own stack. They do not touch other projects' volumes.
* Clean up a layout: `docker compose <same -f/--profile flags> down --volumes` (volumes hold node identities and
  model downloads; `--volumes` deletes them).
* Ports: only `127.0.0.1` by default. Publishing to the LAN is an explicit setting (`*_BIND`).
* Logs: `docker compose <flags> logs -f <service>`. Hardening check of a running stack:
  `python3 scripts/compose-hardening-check.py --running`.
* Image names: built locally images are `p2p-ai/<name>:dev`; release images are pinned by digest ([run-signed-release.md](run-signed-release.md)).

## 3. Layout 1: component dev stack (mock Ollama)

Gateway + one node + a test-only mock Ollama. No GPU, no download, no real model: it proves the wiring.

```bash
python deploy/generate_env.py
docker compose -f deploy/compose.yml --env-file deploy/.env up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile test run --rm smoke
docker compose -f deploy/compose.yml --env-file deploy/.env --profile test down --volumes
```

Variants (set the variable in front of both the `up` and `run` commands):

| Variable | Values | Effect |
|---|---|---|
| `NODE_LANG` | `python` (default), `go`, `rust`, `typescript`, `cpp` | which node implementation to build and run |
| `GATEWAY_NODE_REQUIRE_APPROVAL` | `true` | smoke tests the approval flow (16 checks instead of 11) |
| `P2P_MODEL` | model tag | model name the mock advertises |
| `GATEWAY_EXEC`, `P2P_NODE_SANDBOX_SOCKET`, `SANDBOX_TOOLKIT`, `SMOKE_SANDBOX=1` + `--profile sandbox` | see section 8 | adds the sandbox runner |

One-command form: `python scripts/p2p.py docker-node`. Details: [../../deploy/README.md](../../deploy/README.md).

## 4. Layout 2: the P2P development stack with real Ollama

This is the stack contributors normally run: **gateway, p2p-node, Ollama, web**, with an `ingress` proxy in front of the
web app and gateway. The gateway has no route to Ollama; only the node does.

### 4.1 One command (also the integration test)

```bash
python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang go       # Linux/macOS: bash scripts/p2p.sh docker-p2p ...
```

Options: `--node-lang python|go|rust|typescript|cpp`, `--model TAG`, `--keep` (leave the stack running), `--report FILE`,
`--logs DIR`, `--latency-baseline N`. It builds the images, pulls the model, runs the end-to-end checks (API path and the
web path with a real session) and cleans up. Full reference: [../commands/p2p-docker-smoke.md](../commands/p2p-docker-smoke.md).
Add `--keep` to explore afterwards.

### 4.2 By hand (a stack you keep)

```bash
export GATEWAY_ADMIN_KEY=... GATEWAY_ENROLL_TOKEN=... GATEWAY_SIGNING_KEY=... OLLAMA_MODEL=llama3.2:1b
# each secret: 16+ random characters, for example python3 -c 'import secrets; print(secrets.token_hex(24))'
docker compose --profile p2p-node up --build --wait -d p2p-ollama   # provider Ollama, internal network only
docker compose --profile p2p-node run --rm p2p-model-init           # download and warm the model once
NODE_LANG=go docker compose --profile p2p-node up --build --wait -d gateway web p2p-node ingress
```

Open the web app through the ingress (port 3000 on loopback). The first admin account comes from `WEB_ADMIN_EMAIL` and
`WEB_ADMIN_PASSWORD` (set them in the environment for the `web` service; a long unique passphrase). Full procedure,
ports and the production layout: [../../DEPLOYMENT.md](../../DEPLOYMENT.md) and
[../configuration/docker-compose.md](../configuration/docker-compose.md).

### 4.3 Dev scripts

`bash scripts/dev-stack.sh` / `.\scripts\dev-stack.ps1` (`down` to stop) wrap the legacy direct overlay;
`python scripts/p2p.py stack-up` / `stack-down` run the root web + Go gateway + Ollama stack.

### 4.4 Legacy direct-Ollama overlay (compatibility only)

```bash
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up --build --wait
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama --profile init run --rm ollama-model-init
```

The gateway talks to Ollama directly. Use the P2P layout above for anything new.

## 5. Layout 4: peer node (a compute supplier)

A node + its own Ollama on this machine, attached to a gateway elsewhere. No open port is needed on this machine.

You need three things from the gateway operator: the node address (`https://host:8090`), the gateway id, and the
gateway's public key, plus the enrollment token (secret, in a file).

```bash
cd deploy/peer-node
./setup.sh --gateway-url https://gw.example.org:8090 --gateway-id p2p-gateway \
  --pubkey <64 hex> --token-file ~/Downloads/enroll_token --name my-node --models llama3.2:1b
```

PowerShell: `.\deploy\peer-node\setup.ps1 -GatewayUrl ... -GatewayId ... -PubKey ... -TokenFile ...`.
Every option: [../commands/peer-node-setup.md](../commands/peer-node-setup.md). The common choices:

| Want | Option |
|---|---|
| Another language | `--lang go` (default), `rust`, `cpp`, `typescript`, `python` |
| Presets | `--preset minimal` (node + Ollama), `dev` / `dev-debian12`, `dev-ubi9`, `dev-ubuntu2604` (adds the sandbox runner on that OS), `gpu` (NVIDIA) |
| Sandbox on one OS | `--sandbox base|dev-core-debian12|dev-core-ubi9|dev-core-ubuntu2604` (Go node only) |
| Several OS images | run the setup once per OS in a separate checkout with its own `--name` (each OS is its own node) |
| NVIDIA GPU | `--nvidia --gpus "nvidia:RTX 4090:24"` |
| AMD GPU (Linux) | `--amd --gpus "amd:RX 7900 XT:20"` |
| Private CA / pinning | `--ca-file ca.pem`, `--pin <sha256 of the leaf cert>` |
| Published images | `--image ghcr.io/...@sha256:<digest>` (and `--sandbox-image` with `--sandbox`) |
| Write files only | `--no-start`; start later with `docker compose up -d` in the same folder |

Check it: `docker compose logs -f p2p-node` should show an attach; the operator then approves the node (approval is on by
default for a public gateway).

## 6. Layout 5: peer gateway (a network operator)

```bash
cd deploy/gateway
cp .env.example .env && chmod 600 .env       # then fill GATEWAY_ID and the three secrets (python ../generate_env.py helps)
mkdir -p tls && cp /path/fullchain.pem tls/gateway.crt && cp /path/privkey.pem tls/gateway.key
sudo chown 10001:10001 tls/gateway.key && chmod 600 tls/gateway.key        # the gateway's UID
docker compose up -d --build
docker compose exec gateway cat /pub/gateway_public_key_hex                # give this + the id + the token to node owners
```

The gateway refuses to start without TLS (no plaintext off loopback). The API binds to loopback; only the node port (8090)
is published. New nodes get no work until the operator approves them (`POST /v1/admin/nodes/approve` or the admin GUI).

**Opt-in presets** append to `.env` (they hold no secrets):

```bash
cat presets/workspace.env presets/context-pool.env >> .env
docker compose up -d
```

| Preset | Turns on |
|---|---|
| `minimal` | nothing extra (the defaults) |
| `exec` | code runs (`GATEWAY_EXEC=admin`) - needs a node with the sandbox runner |
| `workspace` | projects synced to nodes, workspace tools |
| `context-pool` | per-project search index |
| `agents` | agent runs (+ the MCP endpoint) |
| `all-dev` | everything above, for development only |

Details: [../features/gateway-presets.md](../features/gateway-presets.md). Other gateway languages (Python, Rust, TypeScript)
have release images with no node port; use them only for API work.

**Web app on the gateway host** (profile `web`, HTTPS; the web app verifies the gateway certificate):

```bash
# In .env: GATEWAY_PUBLIC_HOST=<the DNS name in your certificate>, WEB_GATEWAY_CA_FILE=/ca/ca.pem when using a private CA,
# WEB_ADMIN_EMAIL, WEB_ADMIN_PASSWORD, WEB_DATA_KEY; place the CA in ./tls-ca/
docker compose --profile web up -d
```

Then browse `https://<GATEWAY_PUBLIC_HOST>:3000` (port and bind: `WEB_PORT`, `WEB_BIND`). Every variable:
[../configuration/gateway-compose.md](../configuration/gateway-compose.md).

## 7. Layout 6: everything on one machine, with a local HTTPS certificate

```bash
sh deploy/everything/setup.sh --names localhost,127.0.0.1,my-pc.lan        # Windows: .\deploy\everything\setup.ps1
docker compose --env-file deploy/.env -f docker-compose.yml -f deploy/everything/compose.tls.yml \
  --profile p2p-node up -d --build
```

`setup` writes `deploy/.env`, builds the ingress image, makes a **local certificate authority** and a server certificate in
`.local-tls/` (CA key mode 0600, never mounted into a container) and prints how to trust the CA. Open `https://localhost:3000`.
`curl` on Windows needs `--ssl-no-revoke` with a local CA. Model download: run `docker compose ... run --rm p2p-model-init`.
Full guide: [../features/everything-bundle.md](../features/everything-bundle.md).

## 8. Layout 7: sandbox runner and the dev-core OS images

Code jobs (`POST /v1/runs`) run in a locked-down runner next to the node: no network, UID 10002, read-only root, cgroup
limits. Choose the OS image by `SANDBOX_TOOLKIT`:

| `SANDBOX_TOOLKIT` | OS | Contains |
|---|---|---|
| empty / `base` | small base | `sh`, coreutils, Python |
| `dev-core-debian12` | Debian 12 | git, gcc/g++/make, Python + pytest, Node.js |
| `dev-core-ubi9` | Red Hat UBI 9 | same toolset |
| `dev-core-ubuntu2604` | Ubuntu 26.04 | same toolset |

```bash
python deploy/generate_env.py
export NODE_LANG=go GATEWAY_EXEC=all P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock
export SANDBOX_TOOLKIT=dev-core-debian12 SMOKE_SANDBOX=1 SMOKE_SANDBOX_DEV_CORE=1
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test run --rm smoke
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test down -v
```

(`GATEWAY_EXEC=all` is for this isolated dev run only; production uses `admin`.) For a real peer node use `setup.sh --sandbox`
or `--preset dev*`. Full page, run example and limits: [../features/dev-images.md](../features/dev-images.md),
[../features/sandbox-runner.md](../features/sandbox-runner.md).

## 9. Layout 8: the test layouts

Each is one command that builds, runs, reports pass/fail and cleans up. Use `--keep`, `--report FILE`, `--logs DIR` as in 4.1.

| Command | What it proves | Reference |
|---|---|---|
| `python scripts/p2p.py docker-p2p --node-lang <lang>` | real Ollama end to end, API and web path | [p2p-docker-smoke](../commands/p2p-docker-smoke.md) |
| `python scripts/p2p.py docker-multi` | routing between two independent nodes with different models | [p2p-docker-multi](../commands/p2p-docker-multi.md) |
| `python scripts/p2p.py docker-negative` | forged, replayed and disallowed traffic is refused; stale nodes release requests | [p2p-docker-negative](../commands/p2p-docker-negative.md) |
| `python scripts/p2p.py docker-restart` | gateway/node restarts and key rotation | [p2p-docker-restart](../commands/p2p-docker-restart.md) |
| `python scripts/p2p.py docker-federation --node-lang go` | a hub and two member gateways | [p2p-docker-federation](../commands/p2p-docker-federation.md) |
| `python scripts/p2p.py docker-sharded` | layer-sharded real model over mTLS between two containers (needs a model download) | [p2p-docker-sharded](../commands/p2p-docker-sharded.md) |
| `bash scripts/peer-node-tls-test.sh` | a peer node attaching to a TLS gateway on one host | [peer-node-tls-test](../commands/peer-node-tls-test.md) |
| `python3 -I scripts/compose-smoke.py` (against a stack you started) | gateway + web login, CSRF, chat, restart persistence, key revocation | [compose-smoke](../commands/compose-smoke.md) |
| `python3 scripts/compose-hardening-check.py [--running]` | every container is non-root, read-only, caps dropped | [compose-hardening-check](../commands/compose-hardening-check.md) |

Suggested order for a full pass: hardening check, `docker-p2p` for each language, multi, negative, restart, federation, the
sandbox run of section 8, then the release scan ([run-signed-release.md](run-signed-release.md) section 9). Record results as in
[../manual-test-procedure.md](../manual-test-procedure.md). Do not run a test pass in the folder of a stack you use daily.

## 10. Layout 9: optional services and overlays

```bash
python deploy/generate_env.py --postgres && docker compose --profile postgres up -d postgres   # optional, nothing reads it yet
docker compose --profile cache up -d redis                                                    # shared state for gateway replicas
docker compose -f deploy/peer-node/compose.yml -f deploy/peer-node/compose.gpu.yml up -d       # NVIDIA GPU for Ollama (NVIDIA Container Toolkit)
```

Replicas and shared state: [../features/gateway-replicas.md](../features/gateway-replicas.md),
[../features/gateway-shared-state.md](../features/gateway-shared-state.md). AMD GPUs (ROCm, Linux only) and a real Ollama for the dev stack: [gpu-ollama.md](gpu-ollama.md).

> **Warning:** an Ollama running outside Docker (desktop app or service on port 11434) can clash with the one in these stacks (port, GPU memory, wrong models reported). Quit it first.

## 11. How it is secure

Every layout shares: non-root users (10001 gateway/node, 10002 ingress and sandbox), `cap_drop: ALL`, `no-new-privileges`,
read-only root filesystems with tmpfs, resource limits, internal-only model networks, secrets in files or `.env` with mode
0600, TLS where a network is crossed, pinned image digests and an OS package snapshot (CIS Docker 5.x, NIST SC-7, SC-8, AC-6).
`compose-hardening-check.py` enforces these in tests. `INSECURE - DEV ONLY` values (plaintext HTTP, `GATEWAY_EXEC=all`) appear
only in the dev and test layouts.

## 12. Troubleshooting

| Symptom | Fix |
|---|---|
| `required variable ... is missing` | run `python deploy/generate_env.py` (or fill `.env`) |
| port 8080 / 3000 already in use | another stack holds it; stop it or run the test layouts (ephemeral ports) |
| node not attached | `logs p2p-node`: exit code 2 names the bad `P2P_NODE_*` value; `logs gateway` for `hello refused` (token or gateway id) |
| node attached, no work | gateway approval is on: approve the node |
| model pull is slow / fails | `docker compose ... run --rm p2p-model-init` again; check disk space (`max_model_disk_gb`) |
| `permission denied` on `tls/gateway.key` | the key must be owned by UID 10001 and mode 0600 |
| odd model results, a node serving the wrong model, or port 11434 already in use | an Ollama running **outside** Docker (the desktop app or a service on the host) can conflict with the stack: it holds port 11434 and its loaded models are visible to anything that talks to it. See the next section |

### 12.1 A host-level Ollama running next to the Docker stack

Ollama installed directly on the host (desktop app, tray icon or service) listens on port 11434. This can conflict with the Docker setup:

- **Port clash.** A stack that publishes its own Ollama on 11434 fails to start, or you reach the host's Ollama instead of the container's without noticing.
- **Wrong models.** A node pointed at the host (`P2P_NODE_OLLAMA_URL=http://host.docker.internal:11434`) advertises the models that are *currently loaded* in that host Ollama, not the ones you configured, so a leftover loaded model can be the one the network sees.
- **Shared GPU and memory.** A host Ollama that still holds a model in VRAM leaves less for the containers, which can end in out-of-memory errors or a failed model load.

How to avoid it: quit the host Ollama (tray icon, `ollama stop <model>`, or stop the service) before starting a Docker stack that brings its own Ollama, or point the node at the host Ollama on purpose and give nothing else a share of the GPU. Never run both against the same GPU for a test you want to trust. Check what is listening with `ss -ltnp | grep 11434` (Linux) or `netstat -ano | findstr 11434` (Windows).
| web cannot verify the gateway | set `WEB_GATEWAY_CA_FILE` and mount the CA; the name in `GATEWAY_PUBLIC_HOST` must be in the certificate |
| `Cannot connect to the Docker daemon` | start Docker Desktop / the daemon; add yourself to the `docker` group |
| a stale image has no new feature | `docker compose build --no-cache <service>`; the everything setup always rebuilds ingress |
| Alpine package download is blocked (Go node image) | build on a machine with access to the package mirror, then `docker save` / `load` |
