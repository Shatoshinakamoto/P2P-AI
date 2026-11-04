# P2P-AI Deployment Guide

How to run P2P-AI (Distributed AI Inference Network) with Docker Compose for development, and what has to change before anything is exposed to other machines. Every statement here describes the current code. Planned features are marked as planned.

> **Status.** P2P-AI is pre-release. The root `docker-compose.yml` is a **development** stack: every port is bound to loopback and the gateway serves plain HTTP inside a private Docker network. Use it to try the system, not to serve users. See [Production checklist](#production-checklist) and [docs/production-readiness.md](docs/production-readiness.md).
>
> For the CI-verified component stack (Go gateway, NodeBridge and a Python node, CPU and mock Ollama only), see [`deploy/README.md`](deploy/README.md).

## Contents
1. [Components](#components)
2. [Quick start (Docker Compose)](#quick-start-docker-compose)
3. [Running without Docker](#running-without-docker)
4. [Configuration](#configuration)
5. [Production checklist](#production-checklist)
6. [Health checks and logs](#health-checks-and-logs)
7. [Scaling](#scaling)
8. [Troubleshooting](#troubleshooting)
9. [API reference](#api-reference)
10. [License](#license)

## Components

```mermaid
flowchart LR
  B[Browser / API client] --> I[Loopback ingress]
  I --> W[Web frontend]
  I --> G[Go gateway]
  W -->|gateway API only| G
  G -->|authenticated control / inference| BR[NodeBridge]
  BR --> N[P2P node]
  N -->|provider-local only| O[Provider Ollama]
  N <-->|mTLS / signed stage data, future| T[Other provider node]
  G -.->|control plane only| H[Shard plan coordinator]
```

| Component | Source | Port | Purpose |
|---|---|---|---|
| Web front-end | `p2p-ai-model-network/web` (Next.js 16, Node 22) | 3000 | Accounts, chat, admin pages. Stores users, sessions, keys and usage in **SQLite** (`node:sqlite`) at `DB_PATH`. |
| Go gateway | `P2P-AI-Gateways/Go` (Go 1.26, standard library only) | 8080 | OpenAI and Ollama compatible API, API keys, rate limits, node registry and routing. |
| Provider Ollama | `ollama/ollama` image, pinned by digest | private container network | Provider-local model backend. Only its P2P node can reach it; gateway does not have direct network membership. |
| Redis (optional) | `redis:7-alpine`, pinned by digest | 6379 (container only) | Shared gateway state for several replicas (`GATEWAY_REDIS_URL`). |
| Nodes | `P2P-AI-Nodes/*` | private provider networks | Provider-owned workers register through NodeBridge; the root real-Ollama profile currently runs the Python reference node. Other language implementations have separate tests. |
| Stage worker | `distributed-ai-model-network` (`p2p_stage_worker`) | operator's choice | Tail stage of two-node sharded inference over mTLS. See [docs/commands/p2p-stage-worker.md](docs/commands/p2p-stage-worker.md). |
| Runtime tests | `distributed-ai-model-network/Dockerfile` | none | One-shot C++ runtime test image (`--profile test`). |

There is no PostgreSQL service. The web app has always used SQLite; an unused PostgreSQL container with a required password was removed on 2026-11-02.

## Quick start (Docker Compose)

Requirements: Docker Engine 24+ (or Docker Desktop) with Compose v2.17+, about 8 GB of RAM, and disk space for one Ollama model.

### 1. Run the canonical P2P integration
The recommended development test creates a unique isolated Docker project, fresh per-run secrets, a legacy Ollama canary on a separate network, a provider Ollama, Go gateway, NodeBridge and Python node. The gateway has no direct Ollama network membership:

```bash
python scripts/p2p.py docker-p2p --model llama3.2:1b   # Windows 11
bash scripts/p2p.sh docker-p2p --model llama3.2:1b     # Linux/macOS
```

This proves the API request path through the P2P node. Browser chat through the P2P route and the other node-language containers remain separate TODOs.

### 2. Legacy direct compatibility stack (not P2P)
The wrapper scripts below retain the old direct gateway-to-Ollama path for compatibility testing only:
```bash
bash scripts/dev-stack.sh          # Linux, macOS
pwsh scripts/dev-stack.ps1         # Windows
```
They also download the small default model (`llama3.2:1b`). Stop with `bash scripts/dev-stack.sh down`.

To run Compose yourself, export the three required gateway secrets first (each at least 16 random characters, for example from `python3 -c 'import secrets; print(secrets.token_hex(24))'`):
```bash
export GATEWAY_ADMIN_KEY=... GATEWAY_ENROLL_TOKEN=... GATEWAY_SIGNING_KEY=...
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up --build --wait
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama --profile init run --rm ollama-model-init
```

### 3. Create the first web admin (legacy direct compatibility stack)
The web app has **no default accounts** and registration is closed. Create the first admin once by starting the web service with a bootstrap email and password (at least 12 characters; documented placeholders are refused):
```bash
WEB_ADMIN_EMAIL=you@example.com WEB_ADMIN_PASSWORD='a-long-unique-passphrase' docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up -d web
```
The admin is created only if none exists. Then restart without those variables so the password does not stay in the container environment:
```bash
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up -d web
```

### 4. Connect the web app to the gateway (legacy direct compatibility stack)
The web app calls the gateway with a gateway API key. Create one with the admin key and pass it in:
```bash
curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
  -X POST http://127.0.0.1:8080/v1/admin/keys -d '{"name":"web","monthly_token_cap":1000000}'
export WEB_GATEWAY_API_KEY=<the key from the response>
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up -d web
```
The response shows the key once; the gateway stores only its SHA-256 digest, in `GATEWAY_STATE_FILE` on the `gateway_data` volume, so the key keeps working after gateway restarts. Without a key the gateway answers 401, and the web app reports `Gateway returned 401` (HTTP 502) for chat and model lists.

### 5. Check the legacy compatibility stack
```bash
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama ps  # legacy compatibility services
curl -s http://127.0.0.1:8080/health       # gateway
curl -s http://127.0.0.1:3000/api/health   # web: {"status":"ok"}
```
Open http://127.0.0.1:3000 and sign in with the admin you created.

For a full end-to-end check (authentication, chat through the gateway and the web, CSRF, and that gateway keys survive a restart), run `python3 -I scripts/compose-smoke.py` against the legacy direct overlay. It recreates the web container and restarts the gateway, so use it on a development stack. See [docs/commands/compose-smoke.md](docs/commands/compose-smoke.md). CI runs it on every change.

## Running without Docker

| Component | Commands | Reference |
|---|---|---|
| Go gateway | `cd P2P-AI-Gateways/Go && go build -o gateway ./cmd/gateway`, then set `GATEWAY_ADMIN_KEY` and `GATEWAY_OLLAMA_URL` and run `./gateway` | [P2P-AI-Gateways/Go/README.md](P2P-AI-Gateways/Go/README.md), [SPEC.md](P2P-AI-Gateways/SPEC.md) |
| Web front-end | `cd p2p-ai-model-network/web && npm ci && cp .env.example .env && npm run dev` | [web README](p2p-ai-model-network/web/README.md) |
| Ollama | install from ollama.com, `ollama serve`, `ollama pull llama3.2:1b` | https://ollama.com |
| Nodes | per language | [P2P-AI-Nodes/README.md](P2P-AI-Nodes/README.md), [docs/tutorials-quickstart.md](docs/tutorials-quickstart.md) |
| C++ runtime and stage worker | `cmake -S distributed-ai-model-network -B build && cmake --build build && ctest --test-dir build` | [distributed-ai-model-network/BUILD.md](distributed-ai-model-network/BUILD.md) |

The legacy `p2p-ai-model-network/gateway` does not compile and is not supported.

## Configuration

* **Compose file:** every service, variable and security setting is documented in [docs/configuration/docker-compose.md](docs/configuration/docker-compose.md).
* **Gateway:** `GATEWAY_*` variables, listed in [P2P-AI-Gateways/SPEC.md](P2P-AI-Gateways/SPEC.md) and `P2P-AI-Gateways/.env.example`. Native TLS: [P2P-AI-Gateways/docs/TLS.md](P2P-AI-Gateways/docs/TLS.md). Shared state: [docs/features/gateway-shared-state.md](docs/features/gateway-shared-state.md).
* **Web front-end** (read in `p2p-ai-model-network/web/src/lib/config.ts`):

| Variable | Default | Description and security impact |
|---|---|---|
| `DB_PATH` | `./data/p2p.sqlite` (image: `/data/p2p.db`) | SQLite file. Keep it on a persistent volume that only the service user can write. |
| `NODE_ENV` | unset | `production` turns on `Secure` cookies by default. |
| `ENGINE_MODE` | `auto` | `auto` uses Ollama when reachable, `simulated` never calls it, `ollama` requires it. |
| `OLLAMA_URL` | empty | Ollama base URL for direct mode. |
| `GATEWAY_URL` | empty | Gateway base URL. Empty turns gateway mode off. |
| `GATEWAY_API_KEY` | empty | Secret. Gateway API key used for chat. |
| `GATEWAY_ADMIN_KEY` | empty | Secret. Used server-side only, for read-only status and usage pages. Leave empty unless you need those pages. |
| `GATEWAY_ROUTING_MODE` | empty | `climb` or `tiered`, sent as `X-P2P-Mode`. |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | empty | One-time bootstrap of the first admin (12+ characters). Unset after the first start. |
| `ALLOW_REGISTRATION` | `false` | Only the exact value `true` opens self-registration. |
| `COOKIE_SECURE` | `true` when `NODE_ENV=production` | Never set `false` outside local development. |
| `TRUST_PROXY` | `false` | `true` only behind a reverse proxy you control, which sets `X-Forwarded-For`. Otherwise clients can spoof their IP for rate limits. |
| `SESSION_TTL_SEC` | `604800` (7 days) | Session lifetime. |
| `MAX_BODY_BYTES` | `1000000` | Request body limit. |
| `SIMULATED_PEERS` | `true` | Show simulated peers in direct mode. |
| `SIM_SPEED` | `1` | Speed factor for the simulated pipeline (tests). |

Secrets (`GATEWAY_*_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY`, `GATEWAY_API_KEY`, `ADMIN_PASSWORD`, Redis URLs with passwords) come from the environment or a secrets manager. They must never be written into compose files, `.env` files in git, or images.

## Production checklist
None of these are done by the development compose file. Formal compliance (NIST, STIG, CIS) needs an assessment; this list is engineering guidance.

1. **TLS everywhere off the host.** Give the gateway a certificate (`GATEWAY_TLS_CERT`, `GATEWAY_TLS_KEY`) or terminate TLS at a reverse proxy, and remove `GATEWAY_ALLOW_INSECURE_HTTP`. Put the web app behind an HTTPS reverse proxy and set `TRUST_PROXY=true` only there. Nodes should use `https://` gateway URLs with CA or pin settings. Use `rediss://` for Redis on any other network.
2. **Secrets from a manager** (Vault, Kubernetes or OpenShift Secrets with encryption at rest), rotated, at least 16 random characters. Never reuse the development secrets created by `scripts/dev-stack`.
3. **No private node addresses** unless your nodes really live on a private network: set `GATEWAY_ALLOW_PRIVATE_NODES=false` (the default is `true`) so a registering node cannot point the gateway at loopback or RFC 1918 services (SSRF, CWE-918). Link-local and cloud metadata addresses are always blocked.
4. **Images pinned by digest**, scanned by trivy in CI, and rebuilt when Dependabot proposes base-image updates.
5. **Least privilege.** Containers run as non-root with no capabilities and `no-new-privileges`. Keep the gateway's read-only root filesystem.
6. **Backups** of the `web_data` volume (SQLite), the `gateway_data` volume (gateway API key digests and usage) and, if used, Redis. Test restores.
7. **Monitoring** of `/health`, `/api/health`, the gateway's `/metrics` (with its own `GATEWAY_METRICS_TOKEN`), and the security events in the logs (failed logins, rejected keys, `handshake_failed` and `session_rejected` from stage workers).

## Health checks and logs

| Endpoint | Service | Meaning |
|---|---|---|
| `GET /health` | gateway | Process is up. |
| `GET /api/health` | web | 200 `{"status":"ok"}` when the SQLite database answers, 503 otherwise. |
| `ollama list` (container check) | ollama | Ollama answers. |
| `GET /metrics` | gateway | Prometheus metrics (requests, errors, latency, load, nodes, authentication failures). Only when `GATEWAY_METRICS_TOKEN` is set, and only with that token. See [docs/features/gateway-metrics.md](docs/features/gateway-metrics.md). |

Logs go to stdout and stderr. `docker compose logs -f gateway web ollama` follows them. Collect them with your log pipeline (journald, Loki, ELK) and keep them per your retention policy (NIST AU-11).

## Scaling
* **Gateway:** run several replicas behind a load balancer with `GATEWAY_REDIS_URL` set. Rate limits, usage, API keys, the node registry, job status and per-key concurrency limits are shared. The global concurrency limit (`GATEWAY_MAX_CONCURRENT_GLOBAL`) stays per replica, because it protects each replica's own resources.
* **Web front-end:** one instance. SQLite on a local volume does not support several writers on different hosts.
* **Compute:** add nodes. Sharded inference across two machines uses the C++ runtime and `p2p_stage_worker`. It is not yet wired into the gateway's live path (NEXT_TODO.md P1).

## Troubleshooting

| Symptom | Check |
|---|---|
| `docker compose up` stops with `Set GATEWAY_ADMIN_KEY` | Export the three gateway secrets or use `scripts/dev-stack`. |
| Gateway unhealthy | `docker compose logs gateway`. Ollama must be healthy first; secrets must be at least 16 characters. |
| Cannot sign in to the web app | No admin exists yet. See [step 2](#2-create-the-first-web-admin). Check `docker compose logs web` for `[bootstrap]` messages. |
| Web app shows `Gateway returned 401` | Set `WEB_GATEWAY_API_KEY` ([step 3](#3-connect-the-web-app-to-the-gateway-optional)). If it worked before a gateway restart, the key was not persisted: check `docker compose logs gateway` for `saving GATEWAY_STATE_FILE failed`. |
| Gateway exits with `startup error: state file (GATEWAY_STATE_FILE)` | The file on `gateway_data` exists but is not valid JSON or cannot be read. The gateway refuses to start rather than lose the keys. Restore it from a backup, or move it aside to start with no keys. |
| Chat returns no model | Run the `ollama-model-init` step, or `docker compose exec ollama ollama pull <model>`. |
| Web data or gateway keys lost after `down` | `docker compose down -v` deletes volumes, including `web_data` and `gateway_data`. Use `down` without `-v`. |

## API reference
* Gateway HTTP API (OpenAI and Ollama compatible, admin, nodes): [P2P-AI-Gateways/SPEC.md](P2P-AI-Gateways/SPEC.md), [docs/protocol-and-api.md](docs/protocol-and-api.md).
* Web front-end routes: `p2p-ai-model-network/web/src/app/api/`.
* Runtime protocol (sharded inference): `distributed-ai-model-network/protocol/protocol-v0.1.md`.

## License
Apache License 2.0. Copyright 2026 Johnathan Edward Brown. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
