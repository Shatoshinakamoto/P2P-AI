# Restart and key-rotation Docker test (`scripts/p2p.py docker-restart`)

## Purpose
Shows in Docker what happens when the gateway or a node restarts, and when either of them gets a new key:

```mermaid
sequenceDiagram
  participant R as runner
  participant G as gateway
  participant N as node
  participant S as smoke-restart
  R->>S: phase before (user key created, PEER printed)
  R->>G: stop, start (same volumes)
  R->>S: phase gateway-restarted
  R->>G: stop, delete gateway-node.key, start
  R->>S: phase gateway-key-rotated (node must refuse the new gateway's jobs)
  R->>N: stop, start (reads the new gateway key)
  R->>S: phase node-restarted
  R->>N: stop, delete node-<lang>.key, start
  R->>S: phase node-key-rotated (a new peer)
```

The test checks:
* **Gateway restart.** The node attaches again under the same name, so it kept its identity and got a new session. The gateway's node key is unchanged. A user key created before the restart still works, because the gateway keeps API keys in `GATEWAY_STATE_FILE`.
* **Gateway key rotation.** The gateway's node-signing key is deleted and the gateway starts with a new one. The node still trusts the old key (it reads the key file only when it starts), so it must refuse every job from the new gateway. Requests must fail with 5xx, and nothing may reach the node's Ollama. This is the fail-closed case: a gateway the node was not told to trust gets no work done.
* **Node restart.** The node reads the new gateway key, keeps its identity (same name) and serves again.
* **Node key rotation.** The node's identity key is deleted and the node starts with a new one. It is a new peer with another name. The old identity's record goes offline and stays offline. Exactly one node is online, and it serves.
* **No stale jobs.** In every phase after the first, once the node is attached again, the mock Ollama's generation count must equal the count at the end of the previous phase. So no job ran while the stack was changed, and the two refused jobs of the key-rotation phase were not replayed later.

This covers the NEXT_TODO P0.2 restart and key-rotation items and MASTER-TODO section 2 "Restart and key-rotation tests". The Ollama is the test-only mock, so the test needs no model download.

What "the old identity cannot impersonate the new one" rests on: the gateway binds a peer id to `sha256(public key)` and checks every auth against that key. So a deleted or leaked old key can only ever act as the old peer. The negative test checks that binding directly (an auth signed by another key and a peer id that does not match the key are both refused, [p2p-docker-negative.md](p2p-docker-negative.md)). This test checks the result: the new key is a different peer, and the old record never comes back online.

Files:
* `deploy/compose.restart.yml`, the overlay on `deploy/compose.yml` ([configuration/compose-restart.md](../configuration/compose-restart.md));
* `deploy/smoke_restart.py`, the checks, run once per phase;
* `scripts/p2p.py`, function `docker_restart`, the runner.

## Synopsis
```
python scripts/p2p.py docker-restart [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]
bash scripts/p2p.sh docker-restart [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]     # Linux/macOS wrapper
```

## Privileges
The same as [p2p-docker-multi.md](p2p-docker-multi.md):
* a user who can run Docker;
* every container non-root (user 10001), with all capabilities dropped, `no-new-privileges`, a read-only root, a tmpfs `/tmp` and resource limits;
* no internet access once the images are built.

## Options

| Option | Type | Default | Allowed values | What it does and its security effect |
|---|---|---|---|---|
| `--node-lang` | string | `python` | `python`, `go`, `rust`, `typescript`, `cpp` | The node implementation under test (`deploy/Dockerfile.node.<lang>`, image `p2p-ai/node:<lang>`). Allow-listed because it becomes part of a Dockerfile path, an image tag and the path of the identity key the test deletes (`/node/node-<lang>.key`) (CWE-22, CWE-73). |
| `--no-build` | flag | off | | Use the `p2p-ai/node:dev`, `p2p-ai/node:<lang>` and `p2p-ai/gateway:dev` images already on the host. The report records `build: false`. |
| `--keep` | flag | off | | Leave the containers, volumes and the private env file in place; the runner prints the env file path and the `down` command. |
| `--report` | file path | none | a file in an existing directory, not a symbolic link | Write a JSON test report, secrets redacted. See [p2p-test-report.md](p2p-test-report.md). |
| `--logs` | directory path | none | a directory, not a symbolic link | Save every container log to `DIR/<project>.log` before cleanup, secrets redacted, owner-only. |
| `--help`, `-h` | flag | | | Print usage and exit 0. |

### Environment variables
The runner removes ambient credentials, model names and Compose overrides from the environment it gives Docker. The list is `ISOLATED_ENV_DROP` in `scripts/p2p.py`, the same as for `docker-multi`. It then sets `NODE_LANG` and `GATEWAY_NODE_REQUIRE_APPROVAL=false`.

`deploy/smoke_restart.py` reads these inside the `smoke-restart` container:

| Variable | Default | Allowed values | Meaning |
|---|---|---|---|
| `SMOKE_GATEWAY`, `GATEWAY_ADMIN_KEY`, `SMOKE_MODEL`, `SMOKE_NODE_NAME`, `SMOKE_MOCK_OLLAMA_URL` | as for `deploy/smoke.py` | | The gateway's API, its admin key, the node's model, the node's name, and the mock's counters. Without `SMOKE_MOCK_OLLAMA_URL` the generation-count checks are skipped. |
| `SMOKE_PHASE` | none (required) | `before`, `gateway-restarted`, `gateway-key-rotated`, `node-restarted`, `node-key-rotated` | Which phase to check. Anything else exits 2. The runner sets it with `run -e`. |
| `SMOKE_PEER` | none | exactly 6 lowercase hex characters | Required after `before`: the node's name suffix that the first phase printed (`PEER=...`). Anything else exits 2. |
| `SMOKE_NODE_PORT_URL` | `http://gateway:8090` | `http://` or `https://`, no user info | The gateway's node port, for its public key (`GET /v1/node/identity`). |
| `SMOKE_STATE_FILE` | `/data/smoke-restart.json` | a path on the per-run `restart_state` volume | Where the user key, its id, the gateway's public key and the generation count are kept between phases (owner-only). |

### Exit codes
* `0`: every check of every phase passed.
* `1`: a check failed, or the first phase printed no valid `PEER=` line.
* `2`: a bad option, an invalid or missing `SMOKE_*` value, or a passing run whose `--report` could not be written.
* Anything else: the exit code of the first failing Docker step. A key file that does not exist fails its `keytool` step, so a rotation is never assumed.

A failed cleanup prints a warning and keeps the env file, as for `docker-multi`.

## What it does, in order
1. **Per-run project and secrets** (`p2p-ai-restart-<12 hex>`), as for `docker-multi`.
2. **`config --quiet`**, then **`build`** unless `--no-build`.
3. **`up --wait`**: the gateway, the mock and the node.
4. **Phase `before`** (`run --rm --no-deps -e SMOKE_PHASE=before smoke-restart`). One node online. The admin creates a user key, which is saved in the state file. One chat request is answered by exactly one generation in the mock. The smoke prints `PEER=<6 hex>`; the runner keeps it only if it matches `[0-9a-f]{6}`.
5. **Gateway restart.** `stop gateway` (SIGTERM, so the gateway saves its state file), `up --no-deps --wait gateway`, then phase `gateway-restarted`.
6. **Gateway key rotation.** `stop gateway`, `run --rm --no-deps keytool /gw/gateway-node.key` (removes the gateway's signing seed), `up --no-deps --wait gateway`, then phase `gateway-key-rotated`. Two chat requests must both get 5xx, and the mock's count must not move.
7. **Node restart.** `stop node`, `up --no-deps --wait node`, then phase `node-restarted`.
8. **Node key rotation.** `stop node`, `run --rm --no-deps keytool /node/node-<lang>.key` (removes the node's identity seed), `up --no-deps --wait node`, then phase `node-key-rotated`. The old record must go offline, which takes the gateway's 30 s heartbeat timeout. The user key is revoked at the end of this phase and the state file removed.
9. **Cleanup** in a `finally` block, as for `docker-multi`.

Each phase waits up to 120 s for the node to attach again. The node's reconnect backoff doubles up to 60 s, so a slow restart is still caught in time. The whole run took 75 s in the cloud container once the images existed.

## Examples
Basic run:
```
python scripts/p2p.py docker-restart
```
The Rust node, with a report and the logs:
```
python scripts/p2p.py docker-restart --node-lang rust --report out/restart-rust.json --logs out/
```
Every node language, one after another (Bash):
```
for l in python go rust typescript cpp; do python scripts/p2p.py docker-restart --node-lang $l --report out/restart-$l.json || break; done
```
Images already built (for example right after `docker-negative`):
```
python scripts/p2p.py docker-restart --no-build
```

## How it is secure
* **Isolated per run.** A fresh project name and fresh secrets; no host port is published (the gateway's is reset), so the run cannot reach or collide with a stack already on the host.
* **The keytool can only delete one named file.** Its entrypoint is `rm --` (no `-f`, no shell). The runner passes one fixed path per step, the node's built from the allow-listed language. It runs as user 10001 with compose.yml's hardening, has no environment at all (so the admin key is not copied into it), and mounts only the gateway's and the node's data volumes.
* **The user key is kept with care.** It is written only to the per-run `restart_state` volume, through a new 0600 temporary file and an atomic rename, so an existing file or a planted link is never written through (CWE-59, CWE-367, CWE-732). It is revoked in the last phase, and `down --volumes` removes the volume. It is sent only as a bearer header and never printed (CWE-532).
* **Only public keys are compared.** The smoke reads the gateway's public key from `GET /v1/node/identity`; the private seeds never leave their volumes.
* **Plain HTTP on the test network** (INSECURE — DEV ONLY), as in every mock stack.
* **What it proves.** A node keeps its identity across restarts and gets a new session after a gateway restart (NIST SP 800-53 IA-3, SC-23). A node that was not given the gateway's new key refuses its jobs and runs nothing (SC-23, SI-10; fail closed, CWE-345). A new node key makes a new peer, and the old record stays offline (IA-5 key change). No job crosses a restart (SC-24, fail in a known state). These are engineering checks, not a compliance claim.

## Verification (2026-11-08 and 2026-11-09)
* On the maintainer's Windows PC (Docker Desktop), 2026-11-09 03:46 to 03:58 UTC, on `5a4b6df` (this branch with `main` `02c3921`), images built from the repository's Dockerfiles: all five phases passed with each of the five node images (Python, Go, Rust, TypeScript, C++), 34 checks each (6, 7, 7, 6 and 8), exit 0, and nothing was left behind. After `main` `d8e2be9` was merged in (`036e170`), the cloud container ran it again with the Python node: 34/34.
* Docker in the cloud container, Python node, `--no-build`: all five phases passed, 34 checks (6, 7, 7, 6 and 8), twice, and cleanup left no containers or volumes.
* Natively, with the same five phases and steps (the real Go gateway with `GATEWAY_STATE_FILE`, the mock and the node as processes; the node's config written from the gateway's key file at each start, as `deploy/node-native-entrypoint.sh` does): 34/34 with each of the five nodes, Python, Go, Rust, TypeScript and C++. The Go and Rust nodes were built from this tree.
* The cloud container cannot build the other four node images offline, so they ran it on the PC (first bullet).
* Four mutants each make the test fail, in the phase meant to catch it:
  * the gateway without `GATEWAY_STATE_FILE`: phase `gateway-restarted`, the user key gets 401;
  * a gateway that makes a new node key at every start: phase `gateway-restarted`;
  * a Python node without the signature check: phase `gateway-key-rotated`, the jobs get 200 and reach Ollama;
  * a Python node that makes a new identity key at every start: phase `node-restarted`.
* `scripts/test_p2p_runner.py`: five tests of the runner (bad node language refused, phase order with the key paths and the PEER hand-over, a malformed PEER line, a missing key file that stops the test before the gateway starts again, `--no-build` with no secret on a command line).

## Limitations
* The node reads the gateway's public key only at start. After a gateway key rotation, an operator must give every node the new key and restart it; until then the nodes refuse all work. That is the intended fail-closed behaviour, and this test documents it, but it means a key rotation is an outage for every node that has not been updated.
* The old node record stays in the gateway's list (offline) until the gateway restarts. With approval mode on, an operator should revoke the old peer after a node key rotation.
* Approval mode is off here (`GATEWAY_NODE_REQUIRE_APPROVAL=false`); approvals are kept in memory in compose.yml, so a gateway restart would forget them. `docker-smoke` with approval on covers the approval path itself.
* One node at a time; run the command once per language for the matrix.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `ERROR: the first phase did not print the node's PEER line` | The node was not online in time, or its name does not start with `SMOKE_NODE_NAME-`. Read the `node` log. |
| `FAIL the node is online again under the same name` | The node did not attach again within 120 s, or it came back with a new identity. Check that `node_data` is mounted at `/data` and the identity key file is kept. |
| `FAIL ... with the user key created before it: a chat request is answered` (401) | The gateway did not keep its API keys. Check `GATEWAY_STATE_FILE` in `compose.restart.yml` and the gateway log for "saving GATEWAY_STATE_FILE failed". |
| `FAIL the gateway's node key is unchanged after a restart` | The gateway made a new key at start. Check that `gateway_data` is mounted at `/data` and holds `gateway-node.key`. |
| `FAIL a node that still trusts the old key refuses the new gateway's jobs` with 200 | The node accepted a job signed by a key it was not given. Treat it as a security bug. |
| `FAIL no job ran while the stack was changed` | A job ran between phases: the gateway replayed a job across a restart. Treat it as a bug. |
| `keytool` step fails with `No such file or directory` | The key file has another name or path. The node's is `/data/node-<lang>.key` (`deploy/node-native-entrypoint.sh`), the gateway's `GATEWAY_NODE_KEY_FILE`. |
