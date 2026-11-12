# Docker guide: every P2P-AI container setup, step by step

This is the one place for running P2P-AI in Docker. It covers lending your computer to a network, running a gateway,
running everything on one machine, the development stacks, GPUs, and the test layouts. For setup without Docker, see
[tutorial.md](tutorial.md). For the full documentation, see [docs/README.md](docs/README.md).

Run every command from the repository root unless a step says otherwise. On Windows, use PowerShell, the `.ps1` scripts
and `python` instead of `python3`.

## Contents

1. [What runs in Docker, in plain words](#1-what-runs-in-docker-in-plain-words)
2. [Before you start](#2-before-you-start)
3. [Pick a layout](#3-pick-a-layout)
4. [Lend your computer: the peer node](#4-lend-your-computer-the-peer-node)
5. [Host a network: the peer gateway](#5-host-a-network-the-peer-gateway)
6. [Everything on one machine, with local HTTPS](#6-everything-on-one-machine-with-local-https)
7. [The development stack with a real Ollama](#7-the-development-stack-with-a-real-ollama)
8. [The component dev stack with a mock Ollama](#8-the-component-dev-stack-with-a-mock-ollama)
9. [GPUs: NVIDIA, AMD, and the Ollama on your PC](#9-gpus-nvidia-amd-and-the-ollama-on-your-pc)
10. [Code sandboxes and the OS images](#10-code-sandboxes-and-the-os-images)
11. [Internet tools for a node: web runner and egress proxy](#11-internet-tools-for-a-node-web-runner-and-egress-proxy)
12. [Test layouts](#12-test-layouts)
13. [Optional services](#13-optional-services)
14. [What each container can reach](#14-what-each-container-can-reach)
15. [How it is secure](#15-how-it-is-secure)
16. [Troubleshooting](#16-troubleshooting)
17. [Where the files are](#17-where-the-files-are)

## 1. What runs in Docker, in plain words

P2P-AI has three kinds of machine. Docker runs each of them in sealed containers.

* A **node** lends a computer's CPU or GPU. It runs next to its own Ollama, which holds the AI models.
* A **gateway** takes requests from people and apps and hands jobs to nodes.
* The **web app** is the chat and admin website in front of a gateway.

```mermaid
flowchart LR
  U[You, in a browser or app] -->|HTTPS| W[Web app]
  W --> G[Gateway]
  U -->|API key| G
  N[Node] -->|calls out to the node port| G
  G -.->|signed jobs, in the answer to the node| N
  N --> O[(Ollama with the models)]
```

The node always calls the gateway. The gateway never connects to a node, so a node's machine opens no port. Ollama sits
on a private container network with no way out and no port on your machine. A node runs only jobs that carry the
gateway's signature, and only for models you listed.

## 2. Before you start

| You need | Version | Notes |
|---|---|---|
| Docker with Compose | Compose v2.17 or newer | Linux: Docker Engine. Windows: Docker Desktop with the WSL 2 backend. |
| Python | 3.10 or newer | For `deploy/generate_env.py` and `scripts/p2p.py`. |
| Disk space | 10 GB or more | Images plus one small model. Larger models need more. |
| A GPU (optional) | see [section 9](#9-gpus-nvidia-amd-and-the-ollama-on-your-pc) | CPU-only machines work, more slowly. |

> **macOS.** P2P-AI is not built or tested on macOS yet. Docker Desktop on a Mac runs Linux containers inside a Linux
> virtual machine, so what runs there is the Linux setup, and every Mac result in this project comes from that Linux
> environment. Docker on a Mac cannot pass the GPU into a container, so models run on the CPU there.

> **An Ollama outside Docker can clash with these stacks.** The Ollama desktop app or service holds port 11434, keeps
> models in GPU memory and has its own model list. Quit it before you start a stack that brings its own Ollama, or use
> it on purpose with the host-Ollama option in [section 9](#9-gpus-nvidia-amd-and-the-ollama-on-your-pc).

**Secrets.** The stacks need an admin key, an enrollment token and a signing key. Never type them on a command line,
never commit them and never paste them in a chat. Two helpers make them for you:

```bash
python deploy/generate_env.py              # random values in deploy/.env, owner-only, git-ignored; never overwrites
python deploy/generate_env.py --postgres   # only .secrets/postgres_password, for the optional database
```

**Cleaning up.** Stop a layout with the same `-f` and `--profile` flags plus `down`. Add `--volumes` only when you
also want to delete its data, such as node identities and downloaded models.

## 3. Pick a layout

| I want to... | Layout | Real model? | Section |
|---|---|---|---|
| Lend my computer to someone's network | Peer node, `deploy/peer-node/` | yes | [4](#4-lend-your-computer-the-peer-node) |
| Host a network that other people's nodes join | Peer gateway, `deploy/gateway/` | no, nodes bring them | [5](#5-host-a-network-the-peer-gateway) |
| Try the whole system on one machine as a service | Everything bundle, `deploy/everything/` | yes | [6](#6-everything-on-one-machine-with-local-https) |
| Develop with gateway, node, Ollama and web app | Root `docker-compose.yml`, profile `p2p-node` | yes | [7](#7-the-development-stack-with-a-real-ollama) |
| Check wiring fast, in any node language | `deploy/compose.yml` | no, a mock | [8](#8-the-component-dev-stack-with-a-mock-ollama) |
| Run signed code jobs on Debian, UBI or Ubuntu | Sandbox runner, profile `sandbox` | not needed | [10](#10-code-sandboxes-and-the-os-images) |
| Let a node read public web pages for its tools | Web runner and egress proxy, profile `web` | not needed | [11](#11-internet-tools-for-a-node-web-runner-and-egress-proxy) |
| Prove routing, attack refusal, restarts, federation, sharding | Test layouts | mock, sharded is real | [12](#12-test-layouts) |
| Lend my computer, or run a small network, with one folder and isolation checked at every start (experimental) | Volunteer all-in-one, `deploy/volunteer/` | yes | [feature guide](docs/features/volunteer-all-in-one.md) |

**New, experimental: the volunteer all-in-one** ([guide](docs/features/volunteer-all-in-one.md),
[`deploy/volunteer/`](deploy/volunteer/README.md)). One `setup.sh` runs a node, optionally its own gateway with local
HTTPS, Ollama for your GPU (or the Ollama on your PC), a Linux sandbox and web tools. Every internal network has no
address on your machine, and setup proves after every start that no container reaches your LAN, router, machine or
cloud metadata. Two releases are planned: standard (any host) and one with a Windows 11 VM that needs KVM. Linux
environments are in now; Windows, Desktop Commander and Playwright MCP come next. The peer node in section 4 stays the
proven volunteer setup until the comparison runs are done.

```mermaid
flowchart TD
  A[What do you have?] -->|a computer to lend| B[Section 4: peer node]
  A -->|a server to run a network| C[Section 5: peer gateway]
  A -->|one machine, want everything| D[Section 6: everything bundle]
  A -->|I change the code| E[Sections 7 and 8: dev stacks]
  A -->|I test the project| F[Section 12: test layouts]
```

## 4. Lend your computer: the peer node

This runs a node and its own Ollama on your machine and attaches it to a gateway somewhere else. Your machine needs no
open port.

**Step 1. Get four things from the gateway's operator.** The node address (`https://host:8090`), the gateway id, the
gateway's public key (64 hex characters, not secret) and an enrollment token. The token is secret, so get it as a file.
You can compare the key with what the gateway says itself at `https://host:8090/v1/node/identity`.

**Step 2. Run the setup.**

```bash
cd deploy/peer-node
./setup.sh --gateway-url https://gw.example.org:8090 --gateway-id p2p-gateway \
  --pubkey <64 hex> --token-file ~/Downloads/enroll_token --name my-node --models llama3.2:1b
```

```powershell
.\deploy\peer-node\setup.ps1 -GatewayUrl https://gw.example.org:8090 -GatewayId p2p-gateway `
  -PubKey <64 hex> -TokenFile $HOME\Downloads\enroll_token -Name my-node -Models llama3.2:1b
```

The setup writes the settings, stores the token in an owner-only file, downloads the models once and starts the node.

**Step 3. Check it.** `docker compose logs -f p2p-node` shows the node attaching and then sending heartbeats. A public
gateway has approval on, so your node gets work only after the operator approves it.

Common choices:

| I want | Option |
|---|---|
| Another node language | `--lang go` (default), `rust`, `cpp`, `typescript`, `python` |
| A ready set of options | `--preset minimal`, `dev`, `dev-debian12`, `dev-ubi9`, `dev-ubuntu2604` (adds the sandbox on that OS), `gpu` |
| An NVIDIA GPU | `--nvidia --gpus "nvidia:RTX 4090:24"` |
| An AMD GPU on Linux | `--amd --gpus "amd:RX 7900 XT:20"` |
| The Ollama already on my PC, for example an AMD GPU on Windows | `--host-ollama --gpus "amd:RX 7900 XT:20"` ([section 9](#9-gpus-nvidia-amd-and-the-ollama-on-your-pc)) |
| A private certificate authority, or a pinned certificate | `--ca-file ca.pem`, `--pin <sha256 of the certificate>` |
| Signed release images instead of building | `--image ghcr.io/...@sha256:<digest>` ([run-signed-release.md](docs/tutorials/run-signed-release.md)) |
| Only write the files, start later | `--no-start`, then `docker compose up -d` in the same folder |

`--gpus` tells the gateway what your GPU is, because the node container cannot see the GPU itself. Every option:
[docs/commands/peer-node-setup.md](docs/commands/peer-node-setup.md). Every setting:
[docs/configuration/peer-node-compose.md](docs/configuration/peer-node-compose.md).

**Privacy.** Your node sees the prompts it serves. Join only gateways you trust.

## 5. Host a network: the peer gateway

This runs a gateway that nodes on other machines attach to. It needs a TLS certificate, because it refuses plain HTTP
off the machine.

```bash
cd deploy/gateway
cp .env.example .env && chmod 600 .env        # then fill GATEWAY_ID and the three secrets (python ../generate_env.py helps)
mkdir -p tls && cp /path/fullchain.pem tls/gateway.crt && cp /path/privkey.pem tls/gateway.key
sudo chown 10001:10001 tls/gateway.key && chmod 600 tls/gateway.key   # the gateway runs as UID 10001
docker compose up -d --build
docker compose exec gateway cat /pub/gateway_public_key_hex           # give this, the id and the token to node owners
```

Only the node port (8090) is published. The API stays on loopback. New nodes get no work until you approve them in the
admin page or with `POST /v1/admin/nodes/approve` ([API](docs/api/gateway.md#administration)).

**Presets** turn on features. They hold no secrets.

```bash
cat presets/workspace.env presets/context-pool.env >> .env
docker compose up -d
```

| Preset | Turns on |
|---|---|
| `minimal` | nothing extra |
| `exec` | code runs, for admins only; needs a node with the sandbox runner |
| `workspace` | projects synced to nodes, and workspace tools |
| `context-pool` | a search index per project |
| `agents` | agent runs and the MCP endpoint |
| `all-dev` | everything above, for development only |

**The web app on the gateway host.** In `.env`, set `GATEWAY_PUBLIC_HOST` to the name in your certificate,
`WEB_GATEWAY_CA_FILE=/ca/ca.pem` for a private certificate authority, and `WEB_ADMIN_EMAIL`, `WEB_ADMIN_PASSWORD` and
`WEB_DATA_KEY`. Put the CA in `./tls-ca/`. Then:

```bash
docker compose --profile web up -d            # browse https://<GATEWAY_PUBLIC_HOST>:3000
```

Every setting: [docs/configuration/gateway-compose.md](docs/configuration/gateway-compose.md). Presets:
[docs/features/gateway-presets.md](docs/features/gateway-presets.md).

## 6. Everything on one machine, with local HTTPS

Gateway, node, Ollama, web app and an HTTPS front door on one computer, with a certificate authority made just for it.

```bash
sh deploy/everything/setup.sh --names localhost,127.0.0.1,my-pc.lan        # Windows: .\deploy\everything\setup.ps1
docker compose --env-file deploy/.env -f docker-compose.yml -f deploy/everything/compose.tls.yml \
  --profile p2p-node up -d --build
docker compose --env-file deploy/.env -f docker-compose.yml -f deploy/everything/compose.tls.yml \
  --profile p2p-node run --rm p2p-model-init                               # download the model once
```

The setup writes `deploy/.env`, makes the local certificate authority and a server certificate in `.local-tls/`, and
prints how to trust the authority. The authority's key stays owner-only and is never mounted into a container. Open
`https://localhost:3000`. On Windows, `curl` needs `--ssl-no-revoke` with a local authority. Full guide:
[docs/features/everything-bundle.md](docs/features/everything-bundle.md).

## 7. The development stack with a real Ollama

This is the stack contributors usually run: gateway, node, Ollama and web app, with an ingress proxy in front of the web
app and gateway. Only the node can reach Ollama.

**One command,** which is also the main integration test:

```bash
python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang go     # Linux and macOS: bash scripts/p2p.sh docker-p2p ...
```

It builds the images, downloads the model, checks the API path and the web path with a real session, and cleans up.
Options: `--node-lang python|go|rust|typescript|cpp`, `--model TAG`, `--keep` to leave the stack running,
`--report FILE`, `--logs DIR`, `--latency-baseline N`. Reference: [docs/commands/p2p-docker-smoke.md](docs/commands/p2p-docker-smoke.md).

**By hand,** for a stack you keep:

```bash
# Each secret: 16 or more random characters, for example from python3 -c 'import secrets; print(secrets.token_hex(24))'
export GATEWAY_ADMIN_KEY=... GATEWAY_ENROLL_TOKEN=... GATEWAY_SIGNING_KEY=... OLLAMA_MODEL=llama3.2:1b
docker compose --profile p2p-node up --build --wait -d p2p-ollama   # Ollama, on a private network only
docker compose --profile p2p-node run --rm p2p-model-init           # download and warm the model once
NODE_LANG=go docker compose --profile p2p-node up --build --wait -d gateway web p2p-node ingress
```

Open the web app on `127.0.0.1:3000`. The first admin account comes from `WEB_ADMIN_EMAIL` and `WEB_ADMIN_PASSWORD`, set
in the environment of the `web` service. Every setting: [docs/configuration/docker-compose.md](docs/configuration/docker-compose.md).
Production layout: [DEPLOYMENT.md](DEPLOYMENT.md).

Helpers: `python scripts/p2p.py stack-up` and `stack-down` start and stop the root stack.

**Legacy direct-Ollama overlay.** The gateway talks to Ollama itself here, which is not the P2P path. It is kept for
compatibility tests only.

```bash
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up --build --wait
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama --profile init run --rm ollama-model-init
```

## 8. The component dev stack with a mock Ollama

Gateway, one node and a test-only mock Ollama. No GPU, no download, no real model. It proves the wiring in seconds.

```bash
python deploy/generate_env.py
docker compose -f deploy/compose.yml --env-file deploy/.env up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile test run --rm smoke
docker compose -f deploy/compose.yml --env-file deploy/.env --profile test down --volumes
```

Set these in front of both the `up` and the `run` command:

| Variable | Values | Effect |
|---|---|---|
| `NODE_LANG` | `python` (default), `go`, `rust`, `typescript`, `cpp` | which node to build and run |
| `GATEWAY_NODE_REQUIRE_APPROVAL` | `true` | the smoke also tests node approval |
| `P2P_MODEL` | a model tag | the model name the mock advertises |

For a real Ollama in this stack, add `-f deploy/compose.ollama.yml` ([section 9](#9-gpus-nvidia-amd-and-the-ollama-on-your-pc)).
One-command form: `python scripts/p2p.py docker-node`. Every setting: [deploy/README.md](deploy/README.md#the-component-dev-stack).

## 9. GPUs: NVIDIA, AMD, and the Ollama on your PC

The node never sees the GPU. Ollama uses it, and you tell the gateway what it is with `--gpus` or `P2P_NODE_GPUS`.

| Your machine | What works | How |
|---|---|---|
| Linux with NVIDIA | GPU in Docker | NVIDIA driver and the NVIDIA Container Toolkit. Check: `docker run --rm --gpus all ubuntu nvidia-smi` |
| Windows with NVIDIA | GPU in Docker | Docker Desktop with WSL 2 and a current NVIDIA driver |
| Linux with AMD | GPU in Docker | The `amdgpu` driver with ROCm for your card; `/dev/kfd` and `/dev/dri` must exist |
| Windows with AMD | the Ollama installed on Windows, through a guard | Docker Desktop cannot pass an AMD GPU into a container |
| macOS | CPU only in Docker | Docker Desktop on a Mac cannot pass the GPU into a container |

Older AMD cards that ROCm no longer supports, such as the RX 580, fall back to the CPU.

**Peer node.**

```bash
./deploy/peer-node/setup.sh ... --nvidia --gpus "nvidia:RTX 4090:24"
./deploy/peer-node/setup.sh ... --amd --gpus "amd:RX 7900 XT:20"     # reads the host's render and video group ids
```

**Development stacks.** Add a GPU file to the command:

| Stack | Ollama service | NVIDIA file | AMD file |
|---|---|---|---|
| `deploy/peer-node` | `ollama` | `compose.gpu.yml` | `compose.amd.yml` |
| root `docker-compose.yml`, profile `p2p-node` | `p2p-ollama` | `deploy/gpu/p2p-nvidia.yml` | `deploy/gpu/p2p-amd.yml` |
| root, profile `direct-ollama` | `ollama` | `deploy/gpu/nvidia.yml` | `deploy/gpu/amd.yml` |
| `deploy/compose.yml` with `deploy/compose.ollama.yml` | `ollama` | `deploy/gpu/nvidia.yml` | `deploy/gpu/amd.yml` |

```bash
python deploy/generate_env.py
export P2P_MODEL=llama3.2:1b P2P_OLLAMA_MEM_GB=8
F="-f deploy/compose.yml -f deploy/compose.ollama.yml -f deploy/gpu/nvidia.yml"   # or gpu/amd.yml, or no GPU file
docker compose $F --env-file deploy/.env up -d --wait ollama
docker compose $F --env-file deploy/.env --profile init run --rm ollama-pull
docker compose $F --env-file deploy/.env up --build --wait
```

`python scripts/ollama_models.py` suggests models that fit your memory ([docs/files/ollama-models.md](docs/files/ollama-models.md)).
To use the `ollama` command on your machine against the bundled Ollama, add `-f deploy/compose.ollama-port.yml`. It
publishes `127.0.0.1:11500` only, so it never clashes with port 11434.

**The Ollama installed on your PC (host Ollama).** Use this for an AMD GPU on Windows. The bundled Ollama is switched
off, and the node reaches your PC's Ollama only through the **Ollama guard**, an allow-listing proxy.

1. Install Ollama on the PC and keep it on loopback, which is the default.
2. Pull the models on the PC, for example `ollama pull qwen2.5:14b`.
3. Peer node: `.\deploy\peer-node\setup.ps1 ... -HostOllama -Gpus "amd:RX 7900 XT:20"` (Linux and macOS:
   `setup.sh ... --host-ollama`). Dev stack: add `-f deploy/compose.host-ollama.yml` to the section 8 commands, with
   `P2P_MODEL` set to a model the PC has.
4. Check: `docker compose logs ollama-guard` shows `ok` lines, and `ollama ps` on the PC shows the model on the GPU.

The guard forwards chat, generate, embed, show, tags, version and ps, and refuses everything that changes your PC's
Ollama, such as pull, push, create and delete ([API](docs/api/node-local.md#ollama-guard)). Never run the bundled Ollama
and the host Ollama at the same time. Full guides: [docs/tutorials/gpu-ollama.md](docs/tutorials/gpu-ollama.md),
[docs/tutorials/host-ollama-amd.md](docs/tutorials/host-ollama-amd.md), [docs/features/host-ollama.md](docs/features/host-ollama.md).

## 10. Code sandboxes and the OS images

Code jobs run in a locked-down sandbox runner next to the node: no network, a separate user, a read-only root and
resource limits. The gateway signs every job, and the runner checks the signature itself. Pick the OS image with
`SANDBOX_TOOLKIT`:

| `SANDBOX_TOOLKIT` | OS | Contains |
|---|---|---|
| empty or `base` | small base | `sh`, coreutils, Python |
| `dev-core-debian12` | Debian 12 | git, gcc, g++, make, Python with pytest, Node.js |
| `dev-core-ubi9` | Red Hat UBI 9 | the same tools |
| `dev-core-ubuntu2604` | Ubuntu 26.04 | the same tools |

Images with the `dev-data`, `dev-systems` and `dev-web` toolkits exist too ([docs/features/dev-images.md](docs/features/dev-images.md)).

```bash
python deploy/generate_env.py
export NODE_LANG=go GATEWAY_EXEC=all P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock
export SANDBOX_TOOLKIT=dev-core-debian12 SMOKE_SANDBOX=1 SMOKE_SANDBOX_DEV_CORE=1
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test run --rm smoke
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test down -v
```

**INSECURE - DEV ONLY:** `GATEWAY_EXEC=all` lets any key run code. Use it only in this isolated test. Production uses
`admin`. For a real peer node, use `setup.sh --sandbox` or a `--preset dev*`. Details:
[docs/features/sandbox-runner.md](docs/features/sandbox-runner.md).

**Windows test environments.** The sandbox images are Linux. Windows-specific checks run on a real Windows machine
today. The volunteer all-in-one bundle (section 3) will add an optional Windows 11 VM release that needs KVM.

## 11. Internet tools for a node: web runner and egress proxy

**Experimental, off by default.** With profile `web`, a Go node can fetch public web pages for the `web_fetch` tool. The
web runner sits on a sealed network, and its one way out is the egress proxy. The proxy allows only ports 80 and 443 to
public addresses, and it refuses your LAN, your machine, other containers and cloud metadata addresses.

```bash
python deploy/generate_env.py
export NODE_LANG=go P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock GATEWAY_NET_TOOLS=admin \
  GATEWAY_WORKSPACE_SYNC=true GATEWAY_WORKSPACE_TOOLS=true
docker compose -f deploy/compose.yml --env-file deploy/.env --profile web up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile web --profile webtest run --rm --build web-e2e
```

The proxy and runner can also be checked alone with `deploy/compose.egress.yml`. On a peer node, the same pair is the
`web` profile of `deploy/peer-node/compose.yml`. Guides: [docs/commands/smoke-web.md](docs/commands/smoke-web.md),
[docs/features/web-fetch.md](docs/features/web-fetch.md), [docs/features/egress-proxy.md](docs/features/egress-proxy.md).
Settings: [docs/configuration/compose-egress.md](docs/configuration/compose-egress.md).

**A headless browser for `web_browse`** (experimental, 2026-11-12). The web runner's browser image
(`deploy/Dockerfile.web --target browser`: Playwright MCP and Debian's Chromium, about 1.3 GB) opens a page, runs a few
allow-listed steps and returns its text; it stays behind the same egress proxy. On the volunteer all-in-one stack:
`deploy/volunteer/setup.sh --web docs --browser`. Test it alone:

```bash
P2P_EGRESS_MODE=open P2P_WEB_PROBE_BROWSE_URL=http://example.com/ \
  docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml --profile web \
  up --build --abort-on-container-exit --exit-code-from web-check egress web web-check
```

Guide: [docs/features/web-browse.md](docs/features/web-browse.md).

**Docker compose tests on the volunteer's engine** (experimental, off by default, 2026-11-12). The compose broker
(`deploy/Dockerfile.compose-broker`, a small static program on `scratch`) runs a checked compose file for a
gateway-signed `compose_up_test`: on networks that reach only each other, with in-memory volumes and limits, then
removes everything. It is the one container that holds your Docker socket, which is root on your machine: it has no
network, runs only what the gateway signed, and checks the file itself. On the volunteer all-in-one stack it is the
overlay `deploy/volunteer/compose.docker-tests.yml` (profile `docker-tests`); `setup.sh --docker-tests` comes with the
gateway tool. Guide: [docs/features/compose-broker.md](docs/features/compose-broker.md).

## 12. Test layouts

Each command builds, runs, reports pass or fail and cleans up. Each uses its own Compose project name and ports, so it
does not touch a stack you use daily. Add `--keep`, `--report FILE` or `--logs DIR` as in section 7.

| Command | What it proves | Reference |
|---|---|---|
| `python scripts/p2p.py docker-p2p --node-lang <lang>` | a real Ollama end to end, API and web path | [p2p-docker-smoke](docs/commands/p2p-docker-smoke.md) |
| `python scripts/p2p.py docker-multi` | routing between two nodes with different models | [p2p-docker-multi](docs/commands/p2p-docker-multi.md) |
| `python scripts/p2p.py docker-negative` | forged, replayed and disallowed traffic is refused | [p2p-docker-negative](docs/commands/p2p-docker-negative.md) |
| `python scripts/p2p.py docker-restart` | gateway and node restarts, and key rotation | [p2p-docker-restart](docs/commands/p2p-docker-restart.md) |
| `python scripts/p2p.py docker-federation --node-lang go` | a hub and two member gateways | [p2p-docker-federation](docs/commands/p2p-docker-federation.md) |
| `python scripts/p2p.py docker-sharded` | one real model split across two containers over mTLS | [p2p-docker-sharded](docs/commands/p2p-docker-sharded.md) |
| `bash scripts/peer-node-tls-test.sh` | a peer node attaching to a TLS gateway on one host | [peer-node-tls-test](docs/commands/peer-node-tls-test.md) |
| `python3 -I scripts/compose-smoke.py` | sign-in, CSRF, chat, restarts and key revocation, on a stack you started | [compose-smoke](docs/commands/compose-smoke.md) |
| `python3 scripts/compose-hardening-check.py --running` | every container is non-root, read-only and has its capabilities dropped | [compose-hardening-check](docs/commands/compose-hardening-check.md) |
| `bash scripts/load-soak.sh --mode capacity` | load and soak on a two-node stack, and shedding when overloaded | [load-test](docs/commands/load-test.md) |

A full pass, in order: the hardening check, `docker-p2p` for each node language, multi, negative, restart, federation,
the sandbox run of section 10, then the release scan. Record every run in [HistoryTest](HistoryTest/README.md) with
`scripts/history_test.py`.

## 13. Optional services

```bash
python deploy/generate_env.py --postgres && docker compose --profile postgres up -d postgres   # nothing uses it yet
docker compose --profile cache up -d redis                                                    # shared state for gateway replicas
```

The PostgreSQL schema for later is in [deploy/postgres/](deploy/postgres/README.md). Replicas and shared state:
[docs/features/gateway-replicas.md](docs/features/gateway-replicas.md),
[docs/features/gateway-shared-state.md](docs/features/gateway-shared-state.md).

## 14. What each container can reach

| Container | Can reach | Cannot reach |
|---|---|---|
| Ollama (bundled) | only the node, on a private network | the internet, your LAN, your machine; it has no port on your machine |
| Node | its Ollama or the Ollama guard, and the gateway through an ordinary outbound network | the sandbox and web runner except through their Unix sockets |
| Model download job | the Ollama model library, once, then it exits | the node |
| Ollama guard (host-Ollama option) | your PC's Ollama at one fixed address, on the allowed routes only | any other address; it publishes no port |
| Sandbox runner | nothing; it has no network | everything |
| Web runner | only the egress proxy, on a sealed network | everything else |
| Compose broker (Docker tests overlay) | your Docker engine through its socket; it has no network | everything over a network |
| A compose test stack | its own services, on internal networks without a host address | the internet, your LAN, your machine, the node, other containers |
| Egress proxy | public websites on ports 80 and 443 | your LAN, your machine, other containers, cloud metadata |
| Gateway (peer gateway layout) | its own data; it never connects to nodes | nodes; they connect to it |

**What Docker does not do for you.** The node's outbound network is an ordinary Docker network, because it must reach
the gateway. Docker does not stop that network from reaching addresses on your LAN. The node only ever connects to the
gateway address you gave it, but if you want a hard guarantee, add a host firewall rule that lets the node's network
reach only the gateway. The volunteer all-in-one bundle (section 3) keeps Ollama, the node and the web runner on
internal networks whose bridges have no address on your machine (`inhibit_ipv4`) and checks that at every start.

## 15. How it is secure

Every layout shares the same controls, and `scripts/compose-hardening-check.py` enforces them in tests:

* Non-root users (10001 for the gateway and node, 10002 for the ingress and sandbox), `cap_drop: ALL`,
  `no-new-privileges`, read-only root filesystems with tmpfs, and memory and process limits (CIS Docker 5.x, NIST AC-6).
* Private networks for Ollama and the runners, with no way out (NIST SC-7).
* Secrets in owner-only files or a `.env` with mode 0600, never in images (CWE-798, CWE-522).
* TLS wherever a network between machines is crossed, and a node that checks the gateway's key and every job's
  signature (NIST SC-8, CWE-345).
* Base images pinned by digest, Python packages pinned by hash, and OS packages from a dated snapshot (SLSA, NIST
  SP 800-161).

`INSECURE - DEV ONLY` values, such as plain HTTP between containers and `GATEWAY_EXEC=all`, appear only in the dev and
test layouts. Following this guide does not by itself make a deployment compliant with any framework. That needs an
assessment.

## 16. Troubleshooting

| Symptom | Fix |
|---|---|
| `required variable ... is missing` | Run `python deploy/generate_env.py`, or fill in `.env`. |
| Port 8080 or 3000 already in use | Another stack holds it. Stop it, or use the test layouts, which pick their own ports. |
| Node not attached | `docker compose logs p2p-node`: exit code 2 names the bad `P2P_NODE_*` value. `logs gateway` shows `hello refused` for a wrong token or gateway id. |
| Node attached but gets no work | The gateway has approval on. Approve the node. |
| Model download slow or failing | Run the model download job again, and check the free disk space. |
| `permission denied` on `tls/gateway.key` | The key must be owned by UID 10001 with mode 0600. |
| Odd answers, wrong models, or port 11434 in use | An Ollama outside Docker is running. Quit it, or use the host-Ollama option on purpose. Check with `ss -ltnp \| grep 11434` (Linux) or `netstat -ano \| findstr 11434` (Windows). |
| The web app cannot verify the gateway | Set `WEB_GATEWAY_CA_FILE` and mount the CA. The name in `GATEWAY_PUBLIC_HOST` must be in the certificate. |
| `Cannot connect to the Docker daemon` | Start Docker Desktop or the daemon. On Linux, add yourself to the `docker` group. |
| A rebuilt image lacks a new feature | `docker compose build --no-cache <service>`. |
| The guard stays unhealthy (host Ollama) | Docker Desktop could not reach the PC's Ollama. Set `P2P_HOST_OLLAMA_URL` to the PC's LAN address only if you also firewall port 11434 to this PC. |
| Alpine package download blocked (Go node image) | Build on a machine that can reach the package mirror, then move the image with `docker save` and `docker load`. |

## 17. Where the files are

Everything Docker lives in [deploy/](deploy/README.md), plus the root `docker-compose.yml` and
`docker-compose.direct.yml`. The [deploy README](deploy/README.md) lists every file in that folder with one line on what
it does.
