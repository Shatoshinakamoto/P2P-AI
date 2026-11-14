# Self-training Docker test (`scripts/p2p.py docker-selftrain`)

## Purpose
Checks idle evaluation jobs (ADR-023, [features/network-self-training.md](../features/network-self-training.md) sections
2.3 to 2.3f) with the gateway and the nodes as the hardened containers of the compose stack, with each node's opt-in
set the way an operator sets it: the container variable `P2P_NODE_SELF_TRAINING=1`, which
`deploy/node-native-entrypoint.sh` checks and writes into the node file. The native check
([selftrain-e2e.md](selftrain-e2e.md)) runs the same path as plain processes; this one adds the entrypoint, the
container limits and the private compose network. Added 2026-11-14.

```mermaid
flowchart LR
  S[smoke-multi running smoke_selftrain.py] -- "admin key" --> G[gateway<br/>GATEWAY_SELF_TRAINING=true]
  G -- "eval_job (signed)" --> A["node (compose-node)<br/>P2P_NODE_SELF_TRAINING=1"]
  G -- "eval_job (signed)" --> B["node-b (compose-node-b)<br/>P2P_NODE_SELF_TRAINING=1"]
  A --> MA[(mock-ollama)]
  B --> MB[(mock-ollama-b)]
  S -. "GET /mock/stats" .-> MA
  S -. "GET /mock/stats" .-> MB
```

Files:
* `deploy/compose.yml` + `deploy/compose.multi.yml`, the two-node stack of [p2p-docker-multi.md](p2p-docker-multi.md)
  (no host port is published);
* `deploy/smoke_selftrain.py`, the checks, run once inside the compose network (in the `smoke-multi` service, whose
  image `p2p-ai/node:dev` gets the file from `deploy/Dockerfile.node`);
* `scripts/p2p.py`, function `docker_selftrain` and the fixed settings `SELFTRAIN_ENV`.

## Synopsis
```
python scripts/p2p.py docker-selftrain [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]
```

## Privileges
As [p2p-docker-multi.md](p2p-docker-multi.md): a user who can run Docker (on Linux the `docker` group, which is
root-equivalent, or rootless Docker or Podman). Every container keeps the hardening of `deploy/compose.yml` (non-root,
all capabilities dropped, `no-new-privileges`, read-only root, tmpfs `/tmp`, limits).

## Options

| Option | Type | Default | Allowed values | What it does and its security effect |
|---|---|---|---|---|
| `--node-lang` | string | `python` | `python`, `go`, `rust`, `typescript`, `cpp` | Node implementation of both nodes. Allow-listed because it becomes part of a Dockerfile path and an image tag (CWE-22, CWE-73). |
| `--no-build` | flag | off | | Use the `p2p-ai/*` images already on the host. The run then tests whatever those images contain. |
| `--keep` | flag | off | | Leave the containers, volumes and the private env file (it holds the run's admin key, enrollment token and signing key). |
| `--report` | file path | none | a file in an existing directory, not a symbolic link | JSON test report, secrets redacted ([p2p-test-report.md](p2p-test-report.md)). |
| `--logs` | directory path | none | a directory, not a symbolic link | Container logs before cleanup, secrets redacted, owner-only. |
| `--help`, `-h` | flag | | | Usage. |

### Settings the runner sets (fixed, `SELFTRAIN_ENV`)

| Variable | Value | Why |
|---|---|---|
| `GATEWAY_SELF_TRAINING` | `true` | The gateway sends idle evaluation jobs to opted-in nodes. |
| `P2P_NODE_SELF_TRAINING` | `1` | Both node containers opt in (the switch under test). |
| `P2P_NODE_SELF_TRAINING_IDLE_AFTER_S` | `60` | The lowest settling period a node accepts, so the run takes minutes. |
| `P2P_NODE_SELF_TRAINING_NEVER_ON_BATTERY` | `0` | A container has no battery reading; the default would hold the node as `battery_unknown`. Test stack only. |
| `P2P_NODE_SELF_TRAINING_ALLOW_GPU_WITH_LOADED_MODELS` | `1` | The GPU belongs to the (mock) Ollama container, so the node has no GPU figure. Test stack only. |

The ambient-variable rules of [p2p-docker-multi.md](p2p-docker-multi.md) apply: credentials, model names and Compose
overrides are dropped from the environment; the three secrets come only from the per-run env file.

`deploy/smoke_selftrain.py` reads `SMOKE_GATEWAY`, `GATEWAY_ADMIN_KEY`, `SMOKE_MODEL`, `SMOKE_MODEL_B`,
`SMOKE_MOCK_A_URL`, `SMOKE_MOCK_B_URL` (as `smoke_multi.py`) and `SMOKE_SELFTRAIN_WAIT_S` (default 300, 60-900; how
long to wait for the first score row). Invalid values exit 2.

### Exit codes
`0` every check passed; `1` a check failed; `2` a bad option or an invalid `SMOKE_*` value; anything else is the exit
code of the first failing Docker step.

## What it checks
1. The score view `GET /v1/experimental/self-training` answers the admin key with `enabled: true`, and 401 without a key.
2. Within the wait, at least one score row appears, with nothing in flight. Every row: 8 graded tasks, the four task
   categories, 0 to 2 passed per run (the mock echoes the prompt), trust level `trusted`, one of the stack's two models.
   Rows hold counts only: no prompt, no answer, no node name.
3. The two mocks together served exactly 8 generations per stored run. The smoke sends no chat, so every generation
   was an eval.
4. Gateway counters: completed equals sent, none in flight.
5. `POST /v1/admin/self-training/pause` is accepted and shown, then `resume`.

## How it is secure
* No host port, private compose network, per-run secrets, owner-only env file (as `docker-multi`; CWE-532, CIS Docker 5.13).
* The relaxed node rules are fixed values for this test stack and documented above; the idle gate, settling period,
  daily minutes cap and the gateway's trust filter stay in force.
* The smoke validates every input (CWE-20) and prints no secret.

## Examples
```
# Basic: about 5 minutes after the build
python scripts/p2p.py docker-selftrain

# The Go node image, with a report and logs
python scripts/p2p.py docker-selftrain --node-lang go --report st-docker.json --logs st-logs

# Reuse images another test just built
python scripts/p2p.py docker-selftrain --no-build
```

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `FAIL selftrain: at least one score row within 300 s` | a node never turned idle: the host is busy (`cpu_util`), or the image is older than the self-training switch | run on a quieter host, or rebuild (drop `--no-build`); with `--logs`, read the node's status lines |
| `FAIL selftrain: the mocks served exactly 8 generations per stored run` | something else sent requests to the mocks | should not happen (no host port); run again and keep the logs |
| every request to a mock fails, `AttributeError` in the mock's log | an image built from a checkout between 9f40706 and #481 | rebuild from current main |

## Test evidence
Windows PC, Docker Desktop (WSL2), Python node image: [2026-11-14_193553Z_selftrain_97df769](../../HistoryTest/runs/2026-11-14_193553Z_selftrain_97df769/RUN.md), 9 of 9 in 89 s. The first attempt (batch st5b) stopped before Docker with exit 2, because `--report` and `--logs` were not yet accepted by this command ([2026-11-14_191935Z_selftrain_10fdd6b](../../HistoryTest/runs/2026-11-14_191935Z_selftrain_10fdd6b/RUN.md)). More in section 12 of [features/network-self-training.md](../features/network-self-training.md).
