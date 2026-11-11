# `deploy/smoke_toolkits.py` - real run of the gateway-side toolkits

**Purpose.** The Go tests call handlers in one process. This script drives a REAL gateway (binary or container) through its public API: context imports and task markers, the task board with its roles, `suggest_tools`, the toolkit registry versions, and (with a model) an agent run whose task-board change waits for approval. The first part needs no node and no model. EXPERIMENTAL test tooling.

**Synopsis.** `python deploy/smoke_toolkits.py`, or on the compose stack `docker compose ... --profile toolkits run --rm toolkits-e2e`. Needs no privileges; it talks only to `SMOKE_GATEWAY`. Exit 0 only if every check passes; 1 if a check fails; 2 if `GATEWAY_ADMIN_KEY` is missing.

## What it checks
1. Two throw-away keys (owner, viewer), a project with a Go, Python and TypeScript file, committed; the context pool builds.
2. `context_imports` lists imports of each language and not a string literal; `context_symbols` with `kind: import` finds the importer; `context_tasks` lists TODO/FIXME/HACK; `context_outline` shows definitions only.
3. Task board: the viewer cannot add (403); the owner adds (control characters cleaned), updates, the viewer lists; bad input is refused.
4. `suggest_tools` suggests `context_symbols` for a symbol task (skipped when `GATEWAY_ORCHESTRATION_TOOLS` is off); `GET /v1/toolkits` shows context-pool >= 0.5.0 and task-board >= 0.1.0.
5. With the sandbox profile and `GATEWAY_EXEC`: the project is copied to the node; `os_info`, `toolchains`, `packages_list` (and a hostile filter refused), `disk_usage`, `processes`; and `diagnostics` with each of its seven checkers must run in the real sandbox runner and return a result (`files_checked`), the Python one with no error for the project's valid file. This is the only check that passes the checker programs through a real runner, which refuses arguments over 4096 bytes (it would have caught the `quality` 0.1.0 fault). Skipped without the sandbox.
6. With `SMOKE_MODEL`: an agent run with `task_list` and `task_add`; nothing is on the board before the approval; `SMOKE_AUTO_APPROVE=1` approves (or a person does in the web app); the run completes and the task is on the board.

## Environment
| Variable | Default | Meaning / security effect |
|---|---|---|
| `SMOKE_GATEWAY` | `http://gateway:8080` | Gateway to test; the only host contacted. |
| `GATEWAY_ADMIN_KEY` | required | Makes and deletes the throw-away keys. Never printed. |
| `SMOKE_MODEL` | empty | A model the node serves; empty skips the agent run. |
| `SMOKE_SCOPE` | `public` | `own` needs a node the gateway trusts. |
| `SMOKE_AUTO_APPROVE` | `0` | `1` approves without a person. **INSECURE - DEV ONLY**, throw-away stack. |
| `SMOKE_RUN_TIMEOUT_S` | `600` | Wait limit for the agent run. |
| `SMOKE_MODEL_WAIT_S` | `90` | How long to poll `GET /v1/models` for `SMOKE_MODEL` (the node reports its models some seconds after start-up). |

The gateway needs `GATEWAY_CONTEXT_POOL=true`, `GATEWAY_WORKSPACE_TOOLS=true` with `GATEWAY_WORKSPACE_SYNC=true` (and the node listener), `GATEWAY_AGENT_RUNS=true` for the run, `GATEWAY_ORCHESTRATION_TOOLS=true` for `suggest_tools`. The compose file passes `GATEWAY_CONTEXT_POOL` and `GATEWAY_ORCHESTRATION_TOOLS` through (default false).

## Run
Verified in the cloud (2026-11-10) against a locally built gateway binary: 18/18 checks (agent run skipped, no model). On the stack:
```
python deploy/generate_env.py
set GATEWAY_CONTEXT_POOL=true  GATEWAY_ORCHESTRATION_TOOLS=true  GATEWAY_AGENT_RUNS=true
set GATEWAY_WORKSPACE_SYNC=true  GATEWAY_WORKSPACE_TOOLS=true  GATEWAY_NODE_REQUIRE_APPROVAL=false
set SMOKE_MODEL=qwen2.5:14b  SMOKE_AUTO_APPROVE=1
docker compose -f deploy/compose.yml --env-file deploy/.env up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile toolkits run --rm --build toolkits-e2e
```

## Limitations and troubleshooting
- 429 answers are retried (up to 20 times, 1.5 s apart); a gateway with a tight per-key limit makes the run slow.
- The registry version check compares strings, which is right while versions stay below 0.10.
- `the gateway sees the model ... FAIL`, or the run ends `no_capacity`: no attached node serves `SMOKE_MODEL`. The node must reach Ollama (`P2P_NODE_OLLAMA_URL`, on Docker Desktop `http://host.docker.internal:11434`) and the model must be pulled with exactly that name; check `logs\\tk-stack.log` (node) and `ollama list`.
- `index_missing` / build not completed: the project has no readable files; check the commit step.
- Dependencies: Python standard library only; no third-party package added.
