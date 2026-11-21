# scripts/busy_heartbeat_e2e.py

Native end-to-end check that nodes stay routed, and every request is answered, while they run slow model jobs. Added
2026-11-17 after the first real-model load runs ([load-test.md](load-test.md) `--real-model qwen2.5-coder:7b`): with
a model that needs seconds per answer, a busy node's next heartbeat came about 20 s late, the gateway took it for gone,
and only 9 of 103 (Python nodes, [run](../../HistoryTest/runs/2026-11-17_124415Z_load_119d06e/RUN.md)) and 2 of 50
(Go nodes, [run](../../HistoryTest/runs/2026-11-17_130730Z_load_119d06e/RUN.md)) requests were answered. Every earlier
soak and chaos run used the mock Ollama, which answers at once. The fix is described in
[../features/gateway-scheduler.md](../features/gateway-scheduler.md) ("A node that is busy with a real model") and
NODE-SPEC section 4 ("Heartbeats while busy").

## What it does

```mermaid
flowchart LR
  C[4 clients, parallel chats] --> G[Go gateway, default liveness settings]
  G -- signed run_inference --> A[node busy-a]
  G -- signed run_inference --> B[node busy-b]
  A --> O[(real Ollama on loopback, or the busy-model mock)]
  B --> O
```

1. Builds the Go gateway and the chosen node from the checkout (shared with [selftrain-e2e.md](selftrain-e2e.md)) and
   starts them as plain processes on loopback: one gateway with its defaults (heartbeat timeout 30 s,
   acknowledgement timeout 5 s) and two nodes that heartbeat every second, allow two jobs at a time and share one
   Ollama, as `node` and `node-b` share the host Ollama in `deploy/compose.load-real.yml`.
2. Waits until both nodes are online with the model, creates a throw-away API key and sends `--requests` chat requests
   from `--clients` parallel clients (half of them streaming). A `503` "no capacity" (both nodes full) is retried a
   second later; only a request's final answer counts.
3. Samples `GET /v1/status` every second during the load.
4. Checks: every request answered `200`; the median answer took at least 1 s (so the model really was slow); the
   gateway log has no "did not heartbeat again", "did not acknowledge a job" or "closed its held heartbeat" line after
   the load began; both nodes online at every sample.

`--mock-busy S` runs the same check without a model: the test-only mock (`deploy/mock_ollama.py`,
`MOCK_OLLAMA_BUSY_S`) streams every answer for `S` seconds and makes `/api/ps` and `/api/tags` wait while a generation
runs, which is how the busy real model looked from the nodes on the PC. On the code before the fix this mode gives the
PC's result (0 of 12 answered, the same log lines); with the fix 12 of 12.

## Synopsis

```
python3 scripts/busy_heartbeat_e2e.py [--node go|python|typescript|rust|cpp] [--cpp-bin FILE]
    [--ollama-url URL] [--model NAME] [--clients N] [--requests N] [--max-tokens N] [--mock-busy S]
    [--mock-tags-ms MS] [--mock-no-stall] [--guard] [--keep]
```

Needs Python 3.9+ and the Go toolchain; per `--node` the same as selftrain-e2e (`cryptography` for Python, `npm ci`
for TypeScript, `cargo` for Rust, CMake or `--cpp-bin` for C++). Without `--mock-busy`, a running Ollama on loopback
that already has `--model` (nothing is pulled). No root, no Docker.

| Flag | Default | Allowed | What it does | Security |
|---|---|---|---|---|
| `--node` | `python` | `go`, `python`, `typescript`, `rust`, `cpp` | Which node implementation both nodes run. | none |
| `--cpp-bin` | none | a file | With `--node cpp`: use this already built `p2pnode`. | Give it a binary you built from this checkout. |
| `--ollama-url` | `http://127.0.0.1:11434` | a loopback `http` URL with a port | The real Ollama both nodes use. | Loopback only (CWE-918): the nodes send prompts there. |
| `--model` | `qwen2.5:0.5b` | an Ollama model name | The model both nodes serve; must already be pulled. Use the model of the PC runs (`qwen2.5-coder:7b`) when comparing with them. | none |
| `--clients` | 4 | 1-16 | Parallel clients. | none |
| `--requests` | 24 | 1-1000 | Requests in total. | none |
| `--max-tokens` | 300 | 16-4096 | Answer cap per request (`max_tokens`). | none |
| `--mock-busy` | 0 (off) | 0-120 | Use the busy-model mock instead of a real Ollama; each answer takes this many seconds. `--model` and `--ollama-url` are then ignored. | Test-only mock, bound to 127.0.0.1. |
| `--mock-tags-ms` | 0 | 0-10000 | With `--mock-busy`: every `/api/tags` takes this many ms (`MOCK_OLLAMA_TAGS_MS`), like the PC's Ollama with 54 models (about 2300). Added 2026-11-21. | Test-only mock. |
| `--mock-no-stall` | off | | With `--mock-busy`: status reads answer at once while a stream runs (`MOCK_OLLAMA_BUSY_STALL=0`), as the real Ollama did in the 2026-11-21 PC runs. | Test-only mock. |
| `--guard` | off | | Puts `deploy/ollama_guard.py` with its default limits (20 requests/s, burst 40, 8 in flight) between the nodes and Ollama, as the host-Ollama Compose stack does, and adds a check that the guard refused nothing. Added 2026-11-21 after the Go nodes' status reads used up the guard's limits on the PC. Note that the plain busy-model mode (status reads stall while a stream runs) fills the guard's 8 in-flight slots with any node, so combine `--guard` with `--mock-no-stall`. | Runs with `GUARD_HOST_ONLY=0` because its upstream is a loopback port (test only); every other guard control stays on. |
| `--keep` | off | | Keep the work folder (logs, configs) and print its path. | It holds the run's throw-away keys; delete it when done. |
| `-h`, `--help` | | | Usage. | none |

Environment variables read: `PATH` (and `SYSTEMROOT` on Windows). Every child gets an environment built from scratch.

Exit codes: `0` every check passed, `1` a check failed, `2` setup error (bad flag, build failure, Ollama not reachable
or without the model, a process did not start).

Output: `PASS:`/`FAIL:` lines, a summary line with the request count, oks, median and longest answer, the retried
refusals and any failed statuses, up to five false-departure log lines, and
`busy-heartbeat-e2e (<node> nodes, <model>): N passed, M failed`.

## Examples

```
python3 scripts/busy_heartbeat_e2e.py --mock-busy 8 --requests 12                 # no model needed, Python nodes
python3 scripts/busy_heartbeat_e2e.py --node go --mock-busy 8 --requests 12
python3 scripts/busy_heartbeat_e2e.py --node go --mock-busy 3 --mock-tags-ms 2300 --mock-no-stall --guard --clients 8 --requests 80
python3 scripts/busy_heartbeat_e2e.py --node python --model qwen2.5:0.5b --requests 16   # real Ollama on 11434
python3 scripts/busy_heartbeat_e2e.py --node go --model qwen2.5-coder:7b --clients 2 --requests 40 --keep
```

## Security

- Loopback only, ephemeral ports; keys and tokens per run from a CSPRNG, never printed (CWE-532), in a 0700 folder
  removed afterwards unless `--keep`. The gateway's per-key limits are raised for the throw-away key only
  (test only; production keeps its limits).
- Every option is range- or format-checked (CWE-20); the Ollama URL must be loopback (CWE-918).
- Argument lists, never a shell (CWE-78); children terminated in a `finally` block.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| Exit 2 "Ollama ... does not have ..." | Pull the model first (`ollama pull qwen2.5:0.5b`) or use `--mock-busy`. |
| Requests hang for minutes with a real Ollama, Ollama logs `aborting completion request` much later | Seen once with Ollama 0.40.16 on a 4-core cloud machine: its runner stopped answering queued requests. Restart Ollama; the script varies every prompt to avoid the fully-cached-prompt case that triggered it. Not a gateway or node fault. |
| "the model really took time per answer" fails | The model answers too fast to test anything; raise `--max-tokens` or use a larger model. |

## Test evidence

Runs are listed in [../CHANGELOG.md](../CHANGELOG.md) under 2026-11-17 "Busy nodes stay routed while a real model runs".
