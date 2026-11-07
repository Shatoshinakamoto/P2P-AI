# Root `docker-compose.yml`

## Location, format and loading
* **File:** `docker-compose.yml` at the repository root. Compose Specification (YAML), project name `p2p-ai`.
* **Used by:** `scripts/dev-stack.sh` and `scripts/dev-stack.ps1`, developers running `docker compose` directly, and CI. CI validates it (`docker compose config --quiet` in the `scripts` job), starts it and runs [scripts/compose-smoke.py](../commands/compose-smoke.md) against it (`compose-smoke`), and builds the `web` and `p2p-runtime-tests` images from it (`component-stack`, `build-images`).
* **Precedence:** values written in the file win over image defaults. `${VAR}` references are filled from the shell environment, then from a `.env` file next to the compose file (which must never hold real secrets or be committed). `${VAR:?message}` makes a variable required. `${VAR:-}` makes it optional, defaulting to empty.
* **Reload:** `docker compose up -d <service>` recreates a service whose configuration changed. Environment changes need a recreate, not a restart.
* **Purpose:** a **development** stack. Every host port is bound to `127.0.0.1`. See DEPLOYMENT.md for what production needs.

## Required and optional variables
| Variable | Type | Default | Required | Used by | Description and security impact |
|---|---|---|---|---|---|
| `GATEWAY_ADMIN_KEY` | secret string | none | yes | gateway | Admin bearer key. At least 16 characters; the gateway refuses shorter keys. Supply from a secrets manager or `scripts/dev-stack` (CWE-798). |
| `GATEWAY_ENROLL_TOKEN` | secret string | none | yes | gateway | Token nodes present to register. The gateway refuses a token shorter than 16 characters. |
| `GATEWAY_SIGNING_KEY` | secret string | none | yes | gateway | HMAC key the gateway uses to sign the requests it forwards to nodes, so nodes can check they came from this gateway. The gateway enforces no minimum length: use at least 16 random characters. Every replica needs the same value, and nodes must be updated when it rotates. |
| `GATEWAY_METRICS_TOKEN` | secret string | empty | no | gateway | Bearer token for Prometheus metrics at `http://127.0.0.1:8080/metrics`. Empty turns the endpoint off. At least 16 characters, and different from the admin key and the enrollment token ([features/gateway-metrics.md](../features/gateway-metrics.md)). |
| `GATEWAY_REDIS_URL` | secret URL | empty | no | gateway | Shared state across gateway replicas. With `--profile cache`: `redis://redis:6379/0`. A URL with a password is a secret. Use `rediss://` (TLS) for any Redis outside this private network. |
| `WEB_GATEWAY_API_KEY` | secret string | empty | no | web (`GATEWAY_API_KEY`) | Gateway API key for chat through the gateway. Create one with `POST /v1/admin/keys`. |
| `WEB_ADMIN_EMAIL`, `WEB_ADMIN_PASSWORD` | string, secret | empty | no | web (`ADMIN_EMAIL`, `ADMIN_PASSWORD`) | One-time bootstrap of the first web admin (password at least 12 characters). Ignored once an admin exists. Unset after first start so the password does not stay in the container environment. |
| `OLLAMA_MODEL` | string | `llama3.2:1b` | no | ollama-model-init | Model pulled by the `init` profile. |
<<<<<<< Updated upstream
| `GATEWAY_OLLAMA_URL` | URL or empty | empty | no | gateway | Default closed. The gateway has no network membership in either Ollama network. Direct gateway-to-Ollama compatibility is opt-in only through `docker-compose.direct.yml`; never use that overlay for P2P tests. |
| `P2P_GATEWAY_HOST_PORT`, `P2P_WEB_HOST_PORT` | TCP ports | `8080`, `3000` | no | gateway, web | Loopback host ports; the P2P runner asks Docker for ephemeral ports and discovers the assigned mappings after startup. |
| `P2P_NODE_MAX_CPU_UTIL_PCT` | 1–100 | `100` in P2P test profile | no | p2p-node | Worker overload threshold for the CPU-only Docker integration; production nodes should use stricter local policy. |
| `SMOKE_EXPECT_UNAVAILABLE`, `SMOKE_EXPECT_NODE_OFFLINE` | `0` or `1` | `0` | no | p2p-smoke | Test-only negative mode: require inference to fail with 5xx; the second flag waits for the node to be offline. Set only for outage tests. |
=======
>>>>>>> Stashed changes
| `P2P_GATEWAY_IMAGE`, `P2P_WEB_IMAGE`, `P2P_RUNTIME_TEST_IMAGE` | image reference | `p2p-ai/<name>:dev` | no | gateway, web, p2p-runtime-tests | Image tags to build or pull. CI uses them to publish to GHCR. Pin a digest when pulling a published image. |

`POSTGRES_PASSWORD` is no longer used (2026-11-02). The PostgreSQL service it protected was removed because nothing connected to it.

## Explicit legacy direct-Ollama overlay

`docker-compose.direct.yml` deliberately attaches the gateway to `direct_ollama`, registers `http://ollama:11434`, and adds the legacy Ollama dependency. Use it only for compatibility tests with `--profile direct-ollama`; never include it in P2P integration or provider deployments. The default root Compose gateway has no direct Ollama network path.

## Services

### `ollama` (profile `direct-ollama`, legacy compatibility only)
| Key | Value | Security note |
|---|---|---|
| `image` | `ollama/ollama:0.40.13@sha256:…` | Pinned by digest (CIS Docker 4.2, SLSA). |
<<<<<<< Updated upstream
| `environment.OLLAMA_HOST` | `0.0.0.0:11434` | Listens on its assigned private network. Legacy compatibility Ollama on the direct_ollama network. The default gateway is not attached. |
| `environment.OLLAMA_KEEP_ALIVE` | `-1` | Keeps the warmed model resident for the P2P Docker integration. |
=======
| `environment.OLLAMA_HOST` | `0.0.0.0:11434` | Listens on the private network. Reachable from the host only through the loopback port below. |
>>>>>>> Stashed changes
| `environment.OLLAMA_ORIGINS` | `http://localhost:3000,http://localhost:8080` | CORS allow-list for browser calls. Keep it to origins you serve. |
| `ports` | none by default | Ollama has no authentication: never publish it on `0.0.0.0`. |
| `volumes` | `ollama_data:/root/.ollama` | Model cache. |
| `healthcheck` | `ollama list` | |
| `profiles` | `direct-ollama` | This is a legacy direct-Ollama canary/provider only. The default gateway is not attached to this network. |

<<<<<<< Updated upstream
### `ollama-model-init` (profile `init`; pair with `direct-ollama` for the legacy overlay)
One-shot model pull and warmup against the `ollama` service. Same pinned image. For legacy direct mode run with `docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama --profile init run --rm ollama-model-init`.
=======
### `ollama-model-init` (profile `init`)
One-shot `ollama pull "$OLLAMA_MODEL"` against the `ollama` service. Same pinned image. Run with `docker compose --profile init run --rm ollama-model-init`.
>>>>>>> Stashed changes

### `gateway`
| Key | Value | Security note |
|---|---|---|
| `build` | `deploy/Dockerfile.gateway` | Same image recipe as the CI-verified `deploy/` stack (Go gateway, non-root, digest-pinned bases). |
| `environment.GATEWAY_LISTEN` | `0.0.0.0:8080` | |
| `environment.GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY` | from the environment, required | See the table above. |
<<<<<<< Updated upstream
| `environment.GATEWAY_OLLAMA_URL` | `${GATEWAY_OLLAMA_URL:-}` | Empty by default. The gateway is not attached to `direct_ollama` or `provider_backend`. |
=======
| `environment.GATEWAY_OLLAMA_URL` | `http://ollama:11434` | Registers Ollama as a static node. |
>>>>>>> Stashed changes
| `environment.GATEWAY_MAX_BODY_BYTES` | `16777216` | 16 MiB request body cap (CWE-770). |
| `environment.GATEWAY_ALLOW_INSECURE_HTTP` | `true` | **INSECURE, DEV ONLY.** Plain HTTP on the private network. Remove it and set `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` (or terminate TLS in front) for anything reachable from other hosts. |
| `environment.GATEWAY_ALLOW_PRIVATE_NODES` | `true` | Lets nodes register private and loopback endpoints (needed for Ollama on the compose network). Set `false` in production unless nodes are on a private network (SSRF, CWE-918). |
| `environment.GATEWAY_REDIS_URL` | `${GATEWAY_REDIS_URL:-}` | Optional shared state. |
| `environment.GATEWAY_METRICS_TOKEN` | `${GATEWAY_METRICS_TOKEN:-}` | Optional metrics token. See the table above. |
| `environment.GATEWAY_STATE_FILE` | `/data/gateway-state.json` | Keeps API keys created with `POST /v1/admin/keys` and usage counters across restarts. Only SHA-256 digests of keys are stored, never the keys. The file is written owner-only (0600) and replaced atomically. The gateway refuses to start if the file exists but cannot be read, instead of overwriting it. Before 2026-11-02 this was not set, so every key was lost when the container restarted. |
| `cap_drop` | `[ALL]` | No Linux capabilities (CIS Docker 5.3). |
| `security_opt` | `no-new-privileges:true` | No setuid escalation (CIS Docker 5.25). |
| `read_only` / `tmpfs` | `true` / `/tmp` | Immutable root filesystem (CIS Docker 5.12). |
| `volumes` | `gateway_data:/data` | The only writable path. The image creates `/data` owned by the service user (UID 10001) with mode 0700, and a new named volume copies that. Back it up with the other volumes. `docker compose down -v` deletes it, and with it every gateway API key. |
<<<<<<< Updated upstream
| `ports` | none | Host access is provided by the fixed-upstream ingress proxy. |
| `depends_on` | `ollama` healthy in the normal direct-development stack | The P2P launcher starts this service with `--no-deps` in a separate Compose project and uses `p2p-ollama` instead. |
=======
| `ports` | `127.0.0.1:8080:8080` | Loopback only. |
| `depends_on` | `ollama` healthy | |
>>>>>>> Stashed changes
| `healthcheck` | `wget http://127.0.0.1:8080/health` | |

### `web`
| Key | Value | Security note |
|---|---|---|
| `build` | `p2p-ai-model-network/web/Dockerfile` | Digest-pinned Node 22 base, `npm ci` from the lockfile, standalone server without npm or dev dependencies, runs as user `p2p` (CWE-494, CIS Docker 4.1-4.3). |
| `environment.DB_PATH` | `/data/p2p.db` | SQLite database on the `web_data` volume, the app's only datastore. |
| `environment.GATEWAY_URL` | `http://gateway:8080` | Gateway mode on. |
| `environment.OLLAMA_URL` | not set | The web service must use the gateway; no direct Ollama fallback is configured. |
| `environment.NODE_ENV` | `production` | Turns on `Secure` session cookies. Browsers accept them on `http://127.0.0.1` and `http://localhost`. |
| `environment.GATEWAY_API_KEY` | `${WEB_GATEWAY_API_KEY:-}` | Optional secret. |
| `environment.ADMIN_EMAIL`, `ADMIN_PASSWORD` | `${WEB_ADMIN_EMAIL:-}`, `${WEB_ADMIN_PASSWORD:-}` | Optional one-time bootstrap. Registration stays closed because `ALLOW_REGISTRATION` is not set. |
| `volumes` | `web_data:/data` | Persistent SQLite data. A new named volume copies the image's `/data`, which is owned by `p2p`, so only the service user can write it. Back it up. `docker compose down -v` deletes it. |
| `cap_drop` | `[ALL]` | No Linux capabilities. |
| `security_opt` | `no-new-privileges:true` | |
<<<<<<< Updated upstream
| `ports` | none | Host access is provided by the fixed-upstream ingress proxy. |
=======
| `ports` | `127.0.0.1:3000:3000` | Loopback only. Put an HTTPS reverse proxy in front for other hosts and set `TRUST_PROXY=true` there. |
>>>>>>> Stashed changes
| `depends_on` | `gateway` healthy | |
| `healthcheck` | `node -e fetch('http://127.0.0.1:3000/')` | The image also defines `HEALTHCHECK` on `/api/health`, which checks the database. |

The root filesystem is not read-only yet: Next.js may write its cache under `.next/cache`. TODO(security): test `read_only: true` with a tmpfs for that path.

### `ingress`

| Key | Value | Security note |
|---|---|---|
| `build` | `deploy/Dockerfile.ingress` | Small static Go reverse proxy, pinned Go/Alpine build bases, non-root UID 10002. |
| `upstreams` | fixed `http://gateway:8080` and `http://web:3000` | No client-controlled upstream URL; no generic forward-proxy behavior. |
| `ports` | loopback host gateway/web ports | The only service publishing host ports; publishes through the non-internal `host_access` network. |
| `networks` | `web_control`, `host_access` | Can reach web and gateway; it is not attached to gateway_bridge or either provider network. |
| `cap_drop`, `read_only` | all capabilities, read-only | Fixed-upstream proxy with no writable filesystem requirement. |

The ingress service exists because Docker internal-only bridge networks have no external gateway, and Docker Engine/Docker Desktop may not publish host ports for containers attached only to an internal network. Keep gateway/web on the internal network and publish only through ingress. Verify the actual port mapping on each supported Docker Engine/Desktop version. See [Docker's internal network guidance](https://docs.docker.com/compose/how-tos/networking) and [port publishing reference](https://docs.docker.com/engine/network/port-publishing/).

### `p2p-runtime-tests` (profile `test`)
Builds `distributed-ai-model-network/Dockerfile` and runs `./test_runtime` once. No ports. Run with `docker compose --profile test run --rm p2p-runtime-tests`.

### `redis` (profile `cache`)
| Key | Value | Security note |
|---|---|---|
| `image` | `redis:7-alpine@sha256:…` | Pinned by digest. |
| `command` | `redis-server --appendonly yes` | Durable shared state. |
| `ports` | none | Reachable only on the private network. It has no password here: add `requirepass` (or ACLs) and TLS before any other host can reach it. |
| `volumes` | `redis_data:/data` | |

## P2P network isolation (profile `p2p-node`)

The P2P profile uses a different Ollama service (`p2p-ollama`) and seven purpose-specific Docker networks:

| Network | Members | Purpose |
|---|---|---|
| `web_control` (internal) | web, gateway, ingress, p2p-smoke | Browser ingress to web and web-to-gateway requests |
| `gateway_bridge` (internal) | gateway, bridge, redis | Gateway-to-NodeBridge relay and gateway state cache |
| `direct_ollama` (internal) | gateway, normal ollama, ollama-model-init | Legacy direct-development route only; not the P2P provider network |
| `provider_control` (internal) | bridge, p2p-node | Node-initiated peer authentication, heartbeat, commands and result events |
| `provider_backend` (internal) | p2p-node, p2p-ollama, p2p-model-init | Provider-local Ollama inference only |
| `model_egress` | ollama-model-init, p2p-model-init | Temporary outbound access for model pulls only |
| `host_access` | ingress | Host-published loopback ports; the only network with a host-facing ingress path |


All five runtime networks (`web_control`, `gateway_bridge`, `direct_ollama`, `provider_control`, `provider_backend`) are Docker-internal networks with no general outbound routing. The gateway and web are not members of `provider_control` or `provider_backend`. Web is not on `gateway_bridge`, and the bridge is not on `web_control` or `provider_backend`. The P2P node is the only long-running service attached to both provider networks. The node cannot directly reach the gateway or web; it communicates through NodeBridge. Thus the gateway cannot resolve or connect to the P2P Ollama service, and the bridge cannot access the provider's Ollama API. The one-shot model-init services additionally join `model_egress` so they can download model artifacts; no long-running gateway, web, bridge, node or Ollama service joins that egress network. The `ingress` proxy is the only service on `host_access`, a normal bridge network required for host port publishing. It has fixed upstreams to the web and gateway only; those services themselves remain on their respective internal networks and have no general egress.

The normal development `ollama` service remains on `direct_ollama` for the legacy direct-Ollama development workflow. **Do not start that service in the P2P-only test.** The supported launcher explicitly starts `gateway web p2p-ollama`, initializes the P2P model, then starts `bridge p2p-node`; it does not start the normal `ollama` service. Keep `GATEWAY_OLLAMA_URL` empty. The P2P profile removes `OLLAMA_URL` from the web container so browser requests cannot bypass the gateway.

This is a development HTTP topology, not a production WAN security configuration. Use TLS/mTLS and authenticated trust roots across host boundaries.

## Networks and volumes
* `web_control`, `gateway_bridge`, `direct_ollama`, `provider_control`, `provider_backend`: segmented internal runtime networks. `model_egress`: outbound network attached only to one-shot model-init containers. `host_access`: non-internal network used only by the fixed-upstream ingress proxy for loopback-published host ports.
* `ollama_data` / `p2p_ollama_data`: separate normal-development and P2P-provider model caches. `gateway_data`: gateway API key digests and usage (`GATEWAY_STATE_FILE`). `web_data`: web SQLite database. `redis_data`: Redis append-only file.
* The old `postgres_data` volume is no longer declared. An existing one from an older checkout is left alone by Compose; delete it with `docker volume rm p2p-ai_postgres_data` once you no longer need it.

## Complete example — legacy direct compatibility only
This example intentionally opts into the legacy direct gateway-to-Ollama mode. It is not the P2P architecture. For the canonical P2P path, use the `docker-p2p` runner below. All values are placeholders.
```bash
export GATEWAY_ADMIN_KEY='<48 random hex characters>'
export GATEWAY_ENROLL_TOKEN='<48 random hex characters>'
export GATEWAY_SIGNING_KEY='<48 random hex characters>'
export GATEWAY_REDIS_URL='redis://redis:6379/0'      # with --profile cache; dev network only
export WEB_GATEWAY_API_KEY='<key from POST /v1/admin/keys>'
export WEB_ADMIN_EMAIL='admin@example.com'           # first start only
export WEB_ADMIN_PASSWORD='<a long unique passphrase>' # first start only
export OLLAMA_MODEL='llama3.2:1b'
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama --profile cache up --build --wait
docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama --profile init run --rm ollama-model-init
```
<<<<<<< Updated upstream


## Optional live P2P node profile

The P2P profile is the canonical real-Ollama Docker integration. It runs the gateway with no direct
Ollama network membership, starts a separate legacy Ollama canary on its own network, and starts the
provider Ollama on provider_backend. Only the P2P node can reach provider_backend; the gateway,
NodeBridge, web and ingress must not reach either Ollama service.

Run the supported wrapper:

- Windows 11: `python scripts/p2p.py docker-p2p --model llama3.2:1b`
- Linux/macOS: `bash scripts/p2p.sh docker-p2p --model llama3.2:1b`

The wrapper:
1. Creates a unique Compose project and fresh per-run credentials in a private temporary env file.
2. Starts the gateway, web, legacy Ollama canary and provider Ollama without the direct overlay. Docker allocates ephemeral loopback ingress ports.
3. Pulls and warms the selected model only on provider-local Ollama.
4. Creates the bridge signing identity; the bridge retains the private key and the node receives only the public key.
5. Starts NodeBridge and the provider node, which initiates its outbound NODE-SPEC connection to the bridge.
6. Runs network probes proving the gateway cannot reach the live legacy Ollama canary or provider Ollama, while the node can reach only its provider Ollama and the bridge.
7. Sends inference through gateway → NodeBridge → node → provider Ollama. The legacy canary is deliberately running during this test to detect accidental direct-gateway network access.
8. Removes only the unique test project, its volumes and temporary secret file by default. `--keep` retains the stack and private env file for inspection.

### P2P profile services

| Service | Profile | Purpose / security boundary |
|---|---|---|
| ollama | direct-ollama | Legacy Ollama canary on direct_ollama. The P2P gateway is not attached to this network. |
| p2p-ollama | p2p-node | Real provider Ollama on provider_backend; no gateway, bridge, web or ingress membership. |
| p2p-model-init | p2p-node | One-shot provider model pull/warmup; only this job receives model_egress. |
| ingress | default | Fixed-upstream Go reverse proxy; sole host-facing service, publishes gateway/web ports on loopback. |
| bridge-keygen | p2p-node | Creates bridge Ed25519 identity; private key goes only to p2p_bridge_key, public key to p2p_bridge_pub. |
| bridge | p2p-node | NodeBridge; gateway_bridge + provider_control only; no provider Ollama access or host port. |
| p2p-node | p2p-node | Python reference worker; provider_control + provider_backend only; connects to bridge and its own Ollama. |
| p2p-smoke | p2p-test | One-shot API inference smoke through gateway → bridge → node → provider Ollama. |

### Gateway default-deny routing

The root gateway defaults GATEWAY_OLLAMA_URL to empty and is not attached to either Ollama network.
The explicit `docker-compose.direct.yml` overlay is reserved for legacy compatibility tests and must
never be used by P2P tests or provider deployments. The P2P network checker starts the legacy canary
intentionally and proves the gateway still cannot reach it.

This Docker profile currently validates the Python node. It does not yet prove the other four node
images, browser-to-P2P chat, multi-host inference, or sharded model execution. Those are separate
acceptance gates in [NEXT_TODO.md](../../NEXT_TODO.md).
=======
>>>>>>> Stashed changes
