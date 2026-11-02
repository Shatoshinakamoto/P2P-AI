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
| `P2P_GATEWAY_IMAGE`, `P2P_WEB_IMAGE`, `P2P_RUNTIME_TEST_IMAGE` | image reference | `p2p-ai/<name>:dev` | no | gateway, web, p2p-runtime-tests | Image tags to build or pull. CI uses them to publish to GHCR. Pin a digest when pulling a published image. |

`POSTGRES_PASSWORD` is no longer used (2026-11-02). The PostgreSQL service it protected was removed because nothing connected to it.

## Services

### `ollama`
| Key | Value | Security note |
|---|---|---|
| `image` | `ollama/ollama:0.40.13@sha256:…` | Pinned by digest (CIS Docker 4.2, SLSA). |
| `environment.OLLAMA_HOST` | `0.0.0.0:11434` | Listens on the private network. Reachable from the host only through the loopback port below. |
| `environment.OLLAMA_ORIGINS` | `http://localhost:3000,http://localhost:8080` | CORS allow-list for browser calls. Keep it to origins you serve. |
| `ports` | `127.0.0.1:11434:11434` | Loopback only. Ollama has no authentication: never publish it on `0.0.0.0`. |
| `volumes` | `ollama_data:/root/.ollama` | Model cache. |
| `healthcheck` | `ollama list` | |

### `ollama-model-init` (profile `init`)
One-shot `ollama pull "$OLLAMA_MODEL"` against the `ollama` service. Same pinned image. Run with `docker compose --profile init run --rm ollama-model-init`.

### `gateway`
| Key | Value | Security note |
|---|---|---|
| `build` | `deploy/Dockerfile.gateway` | Same image recipe as the CI-verified `deploy/` stack (Go gateway, non-root, digest-pinned bases). |
| `environment.GATEWAY_LISTEN` | `0.0.0.0:8080` | |
| `environment.GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY` | from the environment, required | See the table above. |
| `environment.GATEWAY_OLLAMA_URL` | `http://ollama:11434` | Registers Ollama as a static node. |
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
| `ports` | `127.0.0.1:8080:8080` | Loopback only. |
| `depends_on` | `ollama` healthy | |
| `healthcheck` | `wget http://127.0.0.1:8080/health` | |

### `web`
| Key | Value | Security note |
|---|---|---|
| `build` | `p2p-ai-model-network/web/Dockerfile` | Digest-pinned Node 22 base, `npm ci` from the lockfile, standalone server without npm or dev dependencies, runs as user `p2p` (CWE-494, CIS Docker 4.1-4.3). |
| `environment.DB_PATH` | `/data/p2p.db` | SQLite database on the `web_data` volume, the app's only datastore. |
| `environment.GATEWAY_URL` | `http://gateway:8080` | Gateway mode on. |
| `environment.OLLAMA_URL` | `http://ollama:11434` | Direct mode and fallbacks. |
| `environment.NODE_ENV` | `production` | Turns on `Secure` session cookies. Browsers accept them on `http://127.0.0.1` and `http://localhost`. |
| `environment.GATEWAY_API_KEY` | `${WEB_GATEWAY_API_KEY:-}` | Optional secret. |
| `environment.ADMIN_EMAIL`, `ADMIN_PASSWORD` | `${WEB_ADMIN_EMAIL:-}`, `${WEB_ADMIN_PASSWORD:-}` | Optional one-time bootstrap. Registration stays closed because `ALLOW_REGISTRATION` is not set. |
| `volumes` | `web_data:/data` | Persistent SQLite data. A new named volume copies the image's `/data`, which is owned by `p2p`, so only the service user can write it. Back it up. `docker compose down -v` deletes it. |
| `cap_drop` | `[ALL]` | No Linux capabilities. |
| `security_opt` | `no-new-privileges:true` | |
| `ports` | `127.0.0.1:3000:3000` | Loopback only. Put an HTTPS reverse proxy in front for other hosts and set `TRUST_PROXY=true` there. |
| `depends_on` | `gateway` healthy | |
| `healthcheck` | `node -e fetch('http://127.0.0.1:3000/')` | The image also defines `HEALTHCHECK` on `/api/health`, which checks the database. |

The root filesystem is not read-only yet: Next.js may write its cache under `.next/cache`. TODO(security): test `read_only: true` with a tmpfs for that path.

### `p2p-runtime-tests` (profile `test`)
Builds `distributed-ai-model-network/Dockerfile` and runs `./test_runtime` once. No ports. Run with `docker compose --profile test run --rm p2p-runtime-tests`.

### `redis` (profile `cache`)
| Key | Value | Security note |
|---|---|---|
| `image` | `redis:7-alpine@sha256:…` | Pinned by digest. |
| `command` | `redis-server --appendonly yes` | Durable shared state. |
| `ports` | none | Reachable only on the private network. It has no password here: add `requirepass` (or ACLs) and TLS before any other host can reach it. |
| `volumes` | `redis_data:/data` | |

## Networks and volumes
* `p2p`: one bridge network for every service.
* `ollama_data`: model cache. `gateway_data`: gateway API key digests and usage (`GATEWAY_STATE_FILE`). `web_data`: web SQLite database. `redis_data`: Redis append-only file.
* The old `postgres_data` volume is no longer declared. An existing one from an older checkout is left alone by Compose; delete it with `docker volume rm p2p-ai_postgres_data` once you no longer need it.

## Complete example
A local run with every optional variable set. All values are placeholders.
```bash
export GATEWAY_ADMIN_KEY='<48 random hex characters>'
export GATEWAY_ENROLL_TOKEN='<48 random hex characters>'
export GATEWAY_SIGNING_KEY='<48 random hex characters>'
export GATEWAY_REDIS_URL='redis://redis:6379/0'      # with --profile cache; dev network only
export WEB_GATEWAY_API_KEY='<key from POST /v1/admin/keys>'
export WEB_ADMIN_EMAIL='admin@example.com'           # first start only
export WEB_ADMIN_PASSWORD='<a long unique passphrase>' # first start only
export OLLAMA_MODEL='llama3.2:1b'
docker compose --profile cache up --build --wait
docker compose --profile init run --rm ollama-model-init
```
