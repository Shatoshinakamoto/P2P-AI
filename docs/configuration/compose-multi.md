# `deploy/compose.multi.yml` (two-node test overlay)

## What it is
A test-only Compose overlay on `deploy/compose.yml`. It adds a second node with its own mock Ollama and a smoke service for the two-node test, [commands/p2p-docker-multi.md](../commands/p2p-docker-multi.md). It is not a deployment file.

* **Location:** `deploy/compose.multi.yml`.
* **Format:** Compose Specification YAML. It uses `extends` and the `!reset` and `!override` merge tags, which older Compose v2 releases do not know; it was tested with Docker Compose v5.6.1. If `docker compose config` rejects a tag, update Compose.
* **Load order:** always after `deploy/compose.yml` (`-f deploy/compose.yml -f deploy/compose.multi.yml`). Later files win, `!reset` clears a value and `!override` replaces a value instead of merging it.
* **Reload:** `docker compose ... up -d <service>` recreates a changed service. The runner builds a fresh project for every run.
* **Secrets:** none in this file. The admin key, enrollment token and signing key come from the per-run env file the runner writes (`--env-file`).

## Keys

| Service and key | Value | Required | What it does and its security effect |
|---|---|---|---|
| `gateway.ports` | `!reset []` | yes | Removes the `127.0.0.1:8080` host port that `compose.yml` publishes. The test cannot collide with or reach another stack on the host, and nothing outside the compose network can reach this gateway (CIS Docker Benchmark 5.13, bind only what is needed). |
| `mock-ollama-b.extends` | `compose.yml` service `mock-ollama` | yes | Copies the mock's image, user, `cap_drop: [ALL]`, `no-new-privileges`, read-only root, tmpfs `/tmp`, network, health check and limits. |
| `mock-ollama-b.environment.MOCK_OLLAMA_MODELS` | `${P2P_MODEL:-mock-model:1b},${P2P_MODEL_B:-mock-model-b:1b}` | yes | The models node B's Ollama has. The runner removes ambient `P2P_MODEL` and `P2P_MODEL_B`, so the defaults apply. |
| `node-b.extends` | `compose.yml` service `node` | yes | Copies the node's image (`p2p-ai/node:${NODE_LANG:-python}`), hardening, limits, entrypoint and the enrollment settings. |
| `node-b.depends_on` | `!override`: `gateway` healthy, `mock-ollama-b` healthy | yes | Node B waits for its own mock only. Without `!override`, `extends` would add node A's `mock-ollama` as well. |
| `node-b.environment.P2P_NODE_NAME` | `compose-node-b` | yes | A distinct name. The gateway lists the node as `compose-node-b-<first 6 hex of its peer id>`, which the smoke checks. |
| `node-b.environment.P2P_NODE_OLLAMA_URL` | `http://mock-ollama-b:11434` | yes | Node B's own provider Ollama, on the private compose network only. |
| `node-b.environment.P2P_NODE_MODELS` | `${P2P_MODEL:-mock-model:1b},${P2P_MODEL_B:-mock-model-b:1b}` | yes | The models node B offers. Node A (`compose.yml`) offers only `P2P_MODEL`. |
| `node-b.volumes` | `!override [gateway_pub:/keys:ro, node_b_data:/data]` | yes | The gateway's public key read-only, and node B's identity key on its own volume. A separate volume makes node B a second, independent peer; keeping it across a restart makes it the same peer again, which phase `b-back` checks. |
| `smoke-multi.extends` | `compose.yml` service `smoke` | yes | Copies the test-tools image (`p2p-ai/node:dev`), hardening, limits and the smoke's gateway and admin key settings. |
| `smoke-multi.profiles` | `!override [test-multi]` | yes | Only the two-node runner starts it; `--profile test` never does. |
| `smoke-multi.depends_on` | `node`, `node-b` started | yes | Ordering for a manual `run`. The runner uses `run --no-deps`, so a phase never restarts a service it stopped on purpose. |
| `smoke-multi.command` | `["python", "smoke_multi.py"]` | yes | The two-node checks instead of `smoke.py`. |
| `smoke-multi.environment.SMOKE_MODEL_B` | `${P2P_MODEL_B:-mock-model-b:1b}` | yes | Model B, served by node B only. |
| `smoke-multi.environment.SMOKE_NODE_NAME_B` | `compose-node-b` | yes | Must match `node-b`'s `P2P_NODE_NAME`. |
| `smoke-multi.environment.SMOKE_MOCK_A_URL`, `SMOKE_MOCK_B_URL` | `http://mock-ollama:11434`, `http://mock-ollama-b:11434` | yes | The mocks' `GET /mock/stats` counters, on the private network. |
| `volumes.node_b_data` | `{}` | yes | Node B's identity key. Removed with `down --volumes` at the end of each run. |

`SMOKE_PHASE` and `SMOKE_PEER_B` are not in the file. The runner sets them per phase with `run -e`.

## Example
The runner does all of this; by hand, from the repository root, with an env file that sets the three secrets (never commit it):
```
docker compose -p p2p-ai-multi-manual -f deploy/compose.yml -f deploy/compose.multi.yml --env-file <private env file> up --build --wait -d
docker compose -p p2p-ai-multi-manual -f deploy/compose.yml -f deploy/compose.multi.yml --env-file <private env file> \
  --profile test-multi run --rm --no-deps -e SMOKE_PHASE=both smoke-multi
docker compose -p p2p-ai-multi-manual -f deploy/compose.yml -f deploy/compose.multi.yml --env-file <private env file> \
  --profile test-multi down --volumes --remove-orphans
```

## Misconfiguration risks
* **Publishing a port again** (removing `ports: !reset []`) exposes a gateway that speaks plain HTTP (INSECURE — DEV ONLY) and collides with the developer stack on 8080.
* **Sharing node A's volume with node B** makes both nodes one peer. The gateway would then see one identity attach twice, and the test would no longer check two independent providers.
* **Dropping `!override` on `node-b.depends_on`** starts node B only after node A's mock too. That hides nothing, but it no longer models two independent providers.
