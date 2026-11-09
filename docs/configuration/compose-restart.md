# `deploy/compose.restart.yml` (restart and key-rotation test overlay)

## What it is
A test-only Compose overlay on `deploy/compose.yml` for the restart and key-rotation test, [commands/p2p-docker-restart.md](../commands/p2p-docker-restart.md). It makes the gateway keep its API keys across a restart, adds the smoke that runs once per phase, and adds a one-shot tool that deletes a key file between phases. It is not a deployment file.

* **Location:** `deploy/compose.restart.yml`.
* **Format:** Compose Specification YAML with `extends` and the `!reset` and `!override` merge tags, like [compose-multi.md](compose-multi.md). Tested with Docker Compose v5.6.1.
* **Load order:** always after `deploy/compose.yml` (`-f deploy/compose.yml -f deploy/compose.restart.yml`).
* **Reload:** the runner builds a fresh project for every run.
* **Secrets:** none in this file. `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN` and `GATEWAY_SIGNING_KEY` come from the per-run env file.

## Keys

| Service and key | Value | Required | What it does and its security effect |
|---|---|---|---|
| `gateway.ports` | `!reset []` | yes | No host port, so the test cannot reach or collide with another stack (CIS Docker Benchmark 5.13). |
| `gateway.environment.GATEWAY_STATE_FILE` | `/data/gateway-state.json` | yes | The gateway keeps API key records and usage there, on its own `gateway_data` volume, so a user key survives a restart, as in `docker-compose.yml` and `deploy/gateway`. The file holds SHA-256 digests of the keys, never the keys; it is written owner-only through a temporary file and a rename; the admin root key is never stored. |
| `smoke-restart.extends` | `compose.yml` service `smoke` | yes | The test-tools image `p2p-ai/node:dev` with the smoke's hardening, limits (256 MiB, 1 CPU, 64 PIDs), admin key, `SMOKE_MODEL`, `SMOKE_NODE_NAME` and `SMOKE_MOCK_OLLAMA_URL`. |
| `smoke-restart.profiles` | `!override [test-restart]` | yes | Only the restart runner starts it; `--profile test` never does. |
| `smoke-restart.depends_on` | `!override`: `gateway` healthy | yes | Ordering for a manual `run`; the runner uses `--no-deps`, so a phase never starts a service a step stopped on purpose. |
| `smoke-restart.command` | `["python", "smoke_restart.py"]` | yes | The restart checks. |
| `smoke-restart.environment.SMOKE_NODE_PORT_URL` | `http://gateway:8090` | yes | The gateway's node port, for its public key. |
| `smoke-restart.environment.SMOKE_STATE_FILE` | `/data/smoke-restart.json` | yes | The user key and the other values kept between phases, on the volume below. Owner-only; the key is revoked in the last phase. |
| `smoke-restart.volumes` | `[restart_state:/data]` | yes | The smoke's only writable path besides `/tmp`. `deploy/Dockerfile.node` creates `/data` owned by UID 10001 and the new volume copies that owner. |
| `keytool.extends` | `compose.yml` service `smoke` | yes | The same image, user 10001 and hardening. |
| `keytool.profiles` | `!override [test-restart]` | yes | Never started by `up`; the runner runs it once per key rotation. |
| `keytool.depends_on` | `!reset {}` | yes | Starts nothing else. |
| `keytool.environment` | `!reset {}` | yes | No environment at all, so the smoke's admin key is not copied into this container (CWE-526). |
| `keytool.entrypoint` | `["rm", "--"]` | yes | Removes the one path the runner passes and nothing else. No `-f`: a missing file fails the step, so a rotation is never assumed. `--` ends option parsing. No shell. |
| `keytool.command` | `[]` | yes | Clears the smoke's command; the runner gives the path. |
| `keytool.volumes` | `[gateway_data:/gw, node_data:/node]` | yes | The gateway's data (its node-signing seed is `/gw/gateway-node.key`) and the node's data (its identity seed is `/node/node-<lang>.key`). Nothing else is mounted. |
| `volumes.restart_state` | `{}` | yes | The smoke's state between phases. Removed with `down --volumes` after each run. |

## Example
The runner does this; by hand, from the repository root, with a private env file that sets the three secrets:
```
docker compose -p p2p-ai-restart-manual -f deploy/compose.yml -f deploy/compose.restart.yml --env-file <private env file> up --build --wait -d
docker compose -p p2p-ai-restart-manual -f deploy/compose.yml -f deploy/compose.restart.yml --env-file <private env file> \
  --profile test-restart run --rm --no-deps -e SMOKE_PHASE=before smoke-restart
# ... the runner's stop, keytool and up steps, and the later phases with -e SMOKE_PEER=<6 hex> ...
docker compose -p p2p-ai-restart-manual -f deploy/compose.yml -f deploy/compose.restart.yml --env-file <private env file> \
  --profile test-restart down --volumes --remove-orphans
```

## Misconfiguration risks
* **Never point the keytool at a real deployment's volumes.** Deleting a gateway's node key cuts off every node until each is given the new key; deleting a node's identity key makes it a new, unapproved peer.
* **Dropping `GATEWAY_STATE_FILE`** makes every API key vanish at a gateway restart; the `gateway-restarted` phase then fails, which is how the test shows the setting matters.
* **Adding `-f` to the keytool's `rm`** would let a wrong path pass silently, and the rotation checks would then test nothing.
* **Publishing a port** exposes plain-HTTP test services (INSECURE — DEV ONLY).
