# `deploy/compose.negative.yml` (negative test overlay)

## What it is
A test-only Compose overlay on `deploy/compose.yml` for the negative test, [commands/p2p-docker-negative.md](../commands/p2p-docker-negative.md). It points the node at a rogue gateway and adds the smoke that checks both sides. It is not a deployment file.

* **Location:** `deploy/compose.negative.yml`.
* **Format:** Compose Specification YAML with `extends` and the `!reset` and `!override` merge tags, like [compose-multi.md](compose-multi.md). Tested with Docker Compose v5.6.1.
* **Load order:** always after `deploy/compose.yml` (`-f deploy/compose.yml -f deploy/compose.negative.yml`).
* **Reload:** the runner builds a fresh project for every run.
* **Secrets:** none in this file. `GATEWAY_ENROLL_TOKEN` and `GATEWAY_ADMIN_KEY` come from the per-run env file.

## Keys

| Service and key | Value | Required | What it does and its security effect |
|---|---|---|---|
| `gateway.ports` | `!reset []` | yes | No host port, so the test cannot reach or collide with another stack (CIS Docker Benchmark 5.13). |
| `rogue-gateway.extends` | `compose.yml` service `mock-ollama` | yes | The test-tools image `p2p-ai/node:dev` with the mock's user, `cap_drop: [ALL]`, `no-new-privileges`, read-only root, tmpfs `/tmp`, network and limits (128 MiB, 1 CPU, 64 PIDs). |
| `rogue-gateway.command` | `["python", "rogue_gateway.py"]` | yes | Runs the rogue gateway instead of the mock. |
| `rogue-gateway.environment.ROGUE_GATEWAY_ID` | `p2p-gateway` | yes | Must equal the node's `P2P_NODE_GATEWAY_ID` (`compose.yml`), so the node trusts the rogue's key. That makes the forged commands a real test, not a trivial `untrusted_gateway`. |
| `rogue-gateway.environment.ROGUE_PUB_FILE` | `/pub/gateway_public_key_hex` | yes | Where the rogue writes its public key. Only the public half is written. |
| `rogue-gateway.volumes` | `[rogue_pub:/pub]` | yes | The rogue's only writable path besides `/tmp`. `deploy/Dockerfile.node` creates `/pub` owned by UID 10001, and the new volume copies that owner, so no capability is needed. |
| `rogue-gateway.healthcheck` | the key file is 64 hex characters and `GET /health` answers; every 2 s, 30 tries | yes | The node starts only once the key it must trust exists. |
| `node.depends_on` | `!override`: `rogue-gateway` healthy, `mock-ollama` healthy | yes | The node under test waits for the rogue, not for the real gateway. |
| `node.environment.P2P_NODE_NAME` | `neg-node` | yes | The name the node reports to the rogue. |
| `node.environment.P2P_NODE_GATEWAY_URL` | `http://rogue-gateway:8090` | yes | The node attaches to the rogue. Everything else (enrollment token, mock Ollama, limits) comes from `compose.yml`. |
| `node.volumes` | `!override [rogue_pub:/keys:ro, node_data:/data]` | yes | The rogue's public key, read-only, in place of the real gateway's; the node's own identity key as usual. |
| `smoke-negative.extends` | `compose.yml` service `smoke` | yes | The test-tools image with the smoke's hardening, limits, admin key, `SMOKE_MODEL` and `SMOKE_MOCK_OLLAMA_URL`. |
| `smoke-negative.profiles` | `!override [test-negative]` | yes | Only the negative runner starts it. |
| `smoke-negative.depends_on` | `!override`: `gateway` healthy, `node` started | yes | Ordering for a manual `run`; the runner uses `--no-deps`. |
| `smoke-negative.command` | `["python", "smoke_negative.py"]` | yes | The negative checks. |
| `smoke-negative.environment.SMOKE_ENROLL_TOKEN` | `${GATEWAY_ENROLL_TOKEN}` | yes | The smoke acts as a node against the real gateway, so it needs the token. **INSECURE — DEV ONLY:** visible to `docker inspect` for the run's lifetime (CWE-526). It is random per run. |
| `smoke-negative.environment.SMOKE_NODE_PORT_URL` | `http://gateway:8090` | yes | The real gateway's node port. |
| `smoke-negative.environment.SMOKE_ROGUE_URL` | `http://rogue-gateway:8090` | yes | The rogue's `GET /rogue/report`. |
| `smoke-negative.environment.SMOKE_NODE_NAME` | `neg-node` | yes | Kept equal to the node's name for the shared smoke helpers. |
| `volumes.rogue_pub` | `{}` | yes | The rogue's public key. Removed with `down --volumes` after each run. |

## Example
The runner does this; by hand, from the repository root, with a private env file that sets the three secrets:
```
docker compose -p p2p-ai-neg-manual -f deploy/compose.yml -f deploy/compose.negative.yml --env-file <private env file> up --build --wait -d
docker compose -p p2p-ai-neg-manual -f deploy/compose.yml -f deploy/compose.negative.yml --env-file <private env file> \
  --profile test-negative run --rm --no-deps smoke-negative
docker compose -p p2p-ai-neg-manual -f deploy/compose.yml -f deploy/compose.negative.yml --env-file <private env file> \
  --profile test-negative down --volumes --remove-orphans
```

## Misconfiguration risks
* **Never use this overlay with a real node or a real deployment.** It points a node at a gateway whose whole purpose is to send forged commands.
* **A different `ROGUE_GATEWAY_ID`** makes the node refuse everything as `untrusted_gateway` before any signature check, so most checks would no longer test what they say.
* **Publishing a port** exposes plain-HTTP test services (INSECURE — DEV ONLY).
