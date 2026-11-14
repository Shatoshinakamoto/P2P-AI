# Two-node Docker test (`scripts/p2p.py docker-multi`)

## Purpose
Checks how the Go gateway routes between two independent nodes, each with its own provider Ollama, as two compute suppliers would run them:

```mermaid
flowchart LR
  S[smoke-multi] -- "admin key, user key" --> G[gateway]
  G -- "node port 8090" --> A["node (compose-node)<br/>model A only"]
  G -- "node port 8090" --> B["node-b (compose-node-b)<br/>models A and B"]
  A --> MA[(mock-ollama)]
  B --> MB[(mock-ollama-b)]
  S -. "GET /mock/stats" .-> MA
  S -. "GET /mock/stats" .-> MB
```

It answers four questions:
* Does a model go only to a node that offers it?
* When a node's Ollama fails, does the gateway use the other node, and does a model with no other provider fail closed?
* When a node stops, does it leave routing at once?
* When the node comes back with the same identity key, is it the same node again, not a second record?

The Ollamas are the test-only mock (`deploy/mock_ollama.py`), so the test needs no model download and runs in a few minutes. Each mock counts the generations it served per model (`GET /mock/stats`). That count tells the smoke which node served each request, without trusting the gateway's own answer.

Files:
* `deploy/compose.multi.yml`, an overlay on `deploy/compose.yml` that adds `mock-ollama-b`, `node-b` and `smoke-multi` ([configuration/compose-multi.md](../configuration/compose-multi.md));
* `deploy/smoke_multi.py`, the checks, run once per phase inside the compose network;
* `deploy/mock_ollama.py`, the mock (one distinct digest per model, generation counters);
* `scripts/p2p.py`, function `docker_multi`, the runner described here.

## Synopsis
```
python scripts/p2p.py docker-multi [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]
bash scripts/p2p.sh docker-multi [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]     # Linux/macOS wrapper
```

## Privileges
* Needs a user who can run Docker: on Linux, membership in the `docker` group (root-equivalent), or rootless Docker or Podman.
* Every container keeps the hardening of `deploy/compose.yml`: a non-root UID, all capabilities dropped, `no-new-privileges`, a read-only root filesystem, a tmpfs `/tmp`, and memory, CPU and process limits.
* No internet access is needed once the images are built. The build itself fetches the pinned base images and hash-pinned packages, like `docker-node`.

## Options

| Option | Type | Default | Allowed values | What it does and its security effect |
|---|---|---|---|---|
| `--node-lang` | string | `python` | `python`, `go`, `rust`, `typescript`, `cpp` | Node implementation of both nodes (`deploy/Dockerfile.node.<lang>`, image `p2p-ai/node:<lang>`). Allow-listed because it becomes part of a Dockerfile path and an image tag (CWE-22, CWE-73). |
| `--no-build` | flag | off | | Skip `docker compose build` and use the `p2p-ai/node:dev`, `p2p-ai/node:<lang>` and `p2p-ai/gateway:dev` images already on the host. Use it right after another test built them, or where the build needs a different route (an offline host). The run then tests whatever those images contain, so the report records `build: false`. |
| `--keep` | flag | off | | Leave the containers, volumes and the private env file in place. The env file holds the run's admin key, enrollment token and signing key. The runner prints its path and the exact `down` command. |
| `--report` | file path | none | a file in an existing directory, not a symbolic link | Write a JSON test report: commit, host, Docker, every step with its exit code and time, the project name, `backend: mock`. The three secrets and the env file path are redacted. See [p2p-test-report.md](p2p-test-report.md). |
| `--logs` | directory path | none | a directory, not a symbolic link | Save every container log of the run to `DIR/<project>.log` before cleanup, secrets redacted, owner-only. See [p2p-test-report.md](p2p-test-report.md). |
| `--help`, `-h` | flag | | | Print usage and exit 0. |

### Environment variables
The runner removes these from the environment it gives Docker, so an ambient value cannot change or leak into the run: `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY`, `GATEWAY_NODE_REQUIRE_APPROVAL`, `NODE_LANG`, `P2P_MODEL`, `P2P_MODEL_B`, `P2P_NODE_RAM_GB`, `P2P_NODE_MAX_CPU_UTIL_PCT`, `COMPOSE_FILE`, `COMPOSE_PROFILES`, `COMPOSE_ENV_FILES` and `COMPOSE_PROJECT_NAME`. It then sets `NODE_LANG` from `--node-lang` and `GATEWAY_NODE_REQUIRE_APPROVAL=false`. The three secrets come only from the per-run env file.

`deploy/smoke_multi.py` reads these inside the `smoke-multi` container; `deploy/compose.multi.yml` and the runner set them:

| Variable | Default | Allowed values | Meaning |
|---|---|---|---|
| `SMOKE_PHASE` | none (required) | `both`, `b-ollama-down`, `b-node-down`, `b-back` | The phase to check. Anything else exits 2. |
| `SMOKE_PEER_B` | none | exactly 6 lowercase hex characters | Node B's name suffix from phase `both`. Required for `b-back`. |
| `SMOKE_MODEL`, `SMOKE_MODEL_B` | `mock-model:1b`, `mock-model-b:1b` | `[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}`, and the two must differ | Model A (both nodes) and model B (node B only). |
| `SMOKE_NODE_NAME`, `SMOKE_NODE_NAME_B` | `compose-node`, `compose-node-b` | `[A-Za-z0-9._-]{1,64}`, and the two must differ | The node names before the gateway's `-<6 hex>` suffix. |
| `SMOKE_MOCK_A_URL`, `SMOKE_MOCK_B_URL` | `http://mock-ollama:11434`, `http://mock-ollama-b:11434` | `http://` or `https://`, no user info | The two mocks' counters. |
| `SMOKE_GATEWAY`, `GATEWAY_ADMIN_KEY` | as for `deploy/smoke.py` | | The gateway and its admin key (from the env file). The key is sent only as a bearer header. |

`deploy/mock_ollama.py` also reads `MOCK_OLLAMA_PORT` (default 11434, 1-65535, anything else exits 2), so a native test can run two mocks on one host. Compose leaves it at the default. `MOCK_OLLAMA_HOST` (default `0.0.0.0`; the only other accepted value is `127.0.0.1`, anything else exits 2) is the bind address: a native run such as [selftrain-e2e.md](selftrain-e2e.md) binds the mock to loopback.

### Exit codes
* `0`: every phase passed. A failed cleanup does not change the exit code; it prints a warning and keeps the env file (see Troubleshooting).
* `1`: a check failed, or phase `both` printed no valid `PEER_B` line.
* `2`: a bad option, an invalid `SMOKE_*` value, or a passing run whose `--report` could not be written.
* Anything else: the exit code of the first failing Docker step.

### Output
Each phase prints `multi-node smoke, phase <name>`, one `PASS <check>` or `FAIL <check>` line per check (a failing check adds a short detail), an `INFO` line where a result is reported but not judged, and `N/M checks passed`. Phase `both` also prints `PEER_B=<6 hex>`.

## What it does, in order
1. **Per-run project and secrets.** A random project name (`p2p-ai-multi-<12 hex>`) and three random secrets (admin key, enrollment token, gateway signing key, 32 bytes each from `secrets`) in an owner-only temporary env file (`secure_temp_file`, an ACL on Windows). No secret is put on a command line.
2. **`docker compose config --quiet`**, then **`build`** unless `--no-build`.
3. **`up --wait`**: the gateway, both mocks and both nodes, waiting up to 180 s for health.
4. **Phase `both`.** Both nodes online, exactly one record each, no other node.
   * Node A advertises only model A. Node B advertises models A and B. `/v1/models` lists each model once.
   * Four requests for model B: all answered, all by node B's Ollama, none by node A's.
   * Four requests for model A: all answered, by the two Ollamas together. An `INFO` line shows the split.
   * Prints `PEER_B=`. The runner accepts only exactly 6 lowercase hex characters and stops with exit 1 otherwise.
5. **`stop mock-ollama-b`**, then **phase `b-ollama-down`.** Node B stays attached, but its Ollama is gone.
   * Four requests for model A: all answered, all by node A's Ollama. The gateway fails over from node B or routes around it.
   * Four requests for model B: every one gets a 5xx error, never an answer from node A.
6. **`up mock-ollama-b`** again, **`stop node-b`**, then **phase `b-node-down`.**
   * Node B is offline, node A is online.
   * Four requests for model A: all by node A, none by node B.
   * Four requests for model B: every one gets 503.
7. **`up node-b`** again (same volume, so the same identity key), then **phase `b-back`** with `SMOKE_PEER_B`.
   * Node B is online under the same name suffix, with exactly one record for each node.
   * Four requests for model B: all answered by node B's Ollama.
8. **Cleanup** (in a `finally` block, so it also runs after a failure):
   * logs are saved if `--logs` was given;
   * `down --volumes --remove-orphans` removes the containers, the network and the per-run volumes, including both identity keys and the gateway's keys;
   * the env file is deleted only if `down` succeeded. Otherwise it is kept, because it is the only way to tear the project down, and the runner prints the command.

Every phase creates its own user key and revokes it at the end. Every smoke run is `run --rm --no-deps`, so starting the smoke cannot restart a service the runner stopped.

## Examples
Basic run:
```
python scripts/p2p.py docker-multi
```
Go nodes, with a report and the logs:
```
python scripts/p2p.py docker-multi --node-lang go --report out/multi-go.json --logs out/
```
Right after `docker-node` built the images, reuse them, and keep the stack to look at it:
```
python scripts/p2p.py docker-node
python scripts/p2p.py docker-multi --no-build --keep
docker compose -p p2p-ai-multi-<hex> -f deploy/compose.yml -f deploy/compose.multi.yml --env-file <printed path> logs gateway
docker compose -p p2p-ai-multi-<hex> -f deploy/compose.yml -f deploy/compose.multi.yml --env-file <printed path> --profile test-multi down --volumes --remove-orphans
```

## How it is secure
* **No host port.** The overlay resets the gateway's published port, so the test cannot collide with or reach a stack already on the host, such as the developer stack on 8080. Only the compose network can reach the gateway and the mocks.
* **The gateway speaks plain HTTP here (INSECURE — DEV ONLY).** That is acceptable only because the compose network has no route in from outside. Real deployments use TLS (`P2P-AI-Gateways/docs/TLS.md`).
* **Secrets per run, never printed.** The env file is owner-only. `REDACT` removes the three secrets and its path from the report and the saved logs (CWE-532). The admin key is visible to `docker inspect` on the gateway for the run's lifetime and dies with the project.
* **Validated inputs (CWE-20).** The node language, the phase, the peer suffix, node and model names and the mock URLs are allow-list checked before use. The runner passes on only a 6-hex peer suffix, and every Docker call is an argument list (no shell, CWE-78).
* **Fail-closed routing is asserted, not assumed** (NIST SP 800-53 SC-7 and SI-10, as a test). A model must never be answered by a node that does not offer it, even when the only node that does is broken.
* **Distinct model digests in the mock.** The node resolves a signed job to a model by digest. With one shared stand-in digest, as the mock had before, a node could run any installed model for any job and the test would not notice.
* **Bounded counters.** `GET /mock/stats` returns counts only, no prompts. The map holds only the installed model names, so requests cannot grow it.

## Verification (2026-11-08)
* Natively, with the Go gateway on `main` `35fa921` (the scheduler from PR #47), two Python nodes and two mocks run as processes: 26/26 checks. The gateway log shows the failover in phase `b-ollama-down` (`node_attempts=2`).
* Three gateway mutants and one harness mutant each make the test fail:
  * no failover after a 5xx;
  * a node that always counts as online;
  * a scheduler that treats every node as having every model;
  * node B coming back with a new identity key.
* Five runner mutants each make `scripts/test_p2p_runner.py` fail:
  * a smoke run without `--no-deps`;
  * phase `b-back` without the peer suffix;
  * a loose `PEER_B` pattern;
  * node B's Ollama never stopped;
  * a secret on a command line.
* Docker in the cloud container, Python nodes, images built offline from the same Dockerfiles and pinned base digests, `--no-build`: all four phases pass (9/9, 6/6, 6/6, 5/5). Cleanup left no containers, volumes or env file.

* **Docker on the maintainer's Windows PC (2026-11-14, Docker Desktop 29.9.2, main 1085c822):** all five node languages, images built from the Dockerfiles: 26 of 26 checks each (9, 6, 6, 5 over the four phases): [python](../../HistoryTest/runs/2026-11-14_121704Z_docker-multi_1085c82/RUN.md), [go](../../HistoryTest/runs/2026-11-14_121906Z_docker-multi_1085c82/RUN.md), [rust](../../HistoryTest/runs/2026-11-14_122019Z_docker-multi_1085c82/RUN.md), [typescript](../../HistoryTest/runs/2026-11-14_122235Z_docker-multi_1085c82/RUN.md), [cpp](../../HistoryTest/runs/2026-11-14_122420Z_docker-multi_1085c82/RUN.md).

## Limitations
* One Docker host and mock Ollamas. It checks routing, failover and identity, not model quality or GPU placement.
* Load spreading is not checked. The requests are sequential, so with nothing in flight the scheduler may pick the same node every time; the `INFO` line shows the split. In the cloud run, node B served all four model A requests.
* Two nodes only, and no overload: a node at its in-flight limit is not tested here. The single-node smoke's cancellation checks cover the per-key concurrency limit.
* Every node language has run it in Docker on the PC (2026-11-14), not yet on a Linux host.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `FAIL both nodes are online and routed, and no other node is` | A node did not attach within 90 s. Read `node` and `node-b` in the printed logs. Enrollment errors mean the env file or the gateway's public key volume is wrong. With approval on, nodes wait for approval; the runner sets `GATEWAY_NODE_REQUIRE_APPROVAL=false`. |
| `ERROR: the first phase did not print node B's PEER_B line` | Node B's name was not `compose-node-b-<6 hex>`, often because phase `both` failed first. Fix that failure. |
| `FAIL model B: 4 requests answered, every one by node B's Ollama` with answers from node A | The gateway sent model B to a node that does not offer it. Treat it as a routing bug (fail-open). |
| `FAIL model A: ... while node B's Ollama is down, all by node A` | The gateway did not fail over after node B's error, or kept choosing node B. Check `node_attempts` in the gateway log. |
| `FAIL node B is back under the same name` | Node B came back with a new identity key: its `node_b_data` volume was removed or not mounted. |
| `SMOKE_PEER_B is missing or invalid` (exit 2) | Phase `b-back` was started without the suffix from phase `both`. The runner passes it; run the phases through the runner. |
| `WARNING: Docker cleanup failed; private env file retained` | Run the printed `down` command, then delete the env file. Never use a broad `docker volume prune` for test cleanup. |
| The images are old after `--no-build` | `--no-build` uses whatever `p2p-ai/*` images the host has. Run without it, or run `docker-node` first. |
