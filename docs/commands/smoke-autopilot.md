# `deploy/smoke_autopilot.py` - real end-to-end run of Autopilot and Auto Improve

**Purpose.** The cloud tests replace the model, the node and the approvals with stubs. This script drives the real thing through a running gateway's public API: a node with a sandbox runner, a real model, a real agent run and the real approval flow. It is EXPERIMENTAL test tooling ([ADR-022](../DECISIONS.md), [feature page](../features/autopilot-and-auto-improve.md)).

**Synopsis.** `python smoke_autopilot.py` (inside the `p2p-ai/node:dev` test image) or `python deploy/smoke_autopilot.py` with the environment below. Needs no privileges; it talks only to `SMOKE_GATEWAY`. Exit 0 only if every check passes, 1 if a check fails, 2 if `GATEWAY_ADMIN_KEY` or `SMOKE_MODEL` is missing.

## What it checks
0. The node is attached and serves `SMOKE_MODEL`, and the model is real: a probe chat must not answer the mock's "hi there" (`SMOKE_REQUIRE_REAL=1`, default). The project copy is requested until the gateway accepts it (the node may attach a little after the stack is up), and its failure shows the gateway's answer.
1. A throw-away user key; both features are on.
2. A tiny project with a bug (`calc.py`) and a failing `unittest`, committed and copied to the node; the baseline test fails in the sandbox.
3. Negative checks: Autopilot is refused before the owner's toggle (403 `project_toggle_off`), without acceptance checks (400) and with a shell string as a check (400).
4. An Autopilot mission with one acceptance check (`unittest`) runs until it ends. Each change that waits for approval is shown and approved by a person in the web app (Experimental page), or by the script when `SMOKE_AUTO_APPROVE=1`. With `SMOKE_AUTO_APPROVE=1` the mission also asks for the gateway's own Auto-approve; when the gateway accepted it (`auto_approve` in the mission view), the script leaves approvals to the gateway, steps in only after one has waited 90 s, and checks that the mission's `auto_approved` counter and `auto_approved` events are at least 1. For each agent run it prints `INFO run ...: tool.text_calls=N run.nudged=N` (information only, not a check). It also prints `INFO plans: bad_json=N no_json=N plan_format_fallback=N` from the mission events: how often a plan was not valid JSON and how often the constrained plan call (`GATEWAY_AUTOPILOT_PLAN_FORMAT`) fell back to a plain call. A line `INFO rollback: snapshot_saved=N rolled_back=N candidate=N rollback_unavailable=N ...` shows whether rollback and best-of-N were used.
5. The mission ended `completed` with reason `checks_passed`; the dossier names the check result, a 64-hex source digest, the agent run(s), tool calls and tokens; an independent `run_tests` passes.
6. An Auto Improve mission completes a cycle and stores proposals from the real model.
7. The admin kill switch stops the running mission and blocks new ones, then is switched back on; switching the features off leaves nothing running.
8. The key is deleted at the end. Evidence (mission, events, dossier, agent run records and events, proposals, final `calc.py`) is written to `SMOKE_OUT_DIR` and printed at the end of the log.

## Environment
| Variable | Default | Meaning / security effect |
|---|---|---|
| `SMOKE_GATEWAY` | `http://gateway:8080` | Gateway to test; the only host contacted. |
| `GATEWAY_ADMIN_KEY` | required | Used only to make and delete the throw-away key and for the kill switch. Never printed. |
| `SMOKE_MODEL` | required | A model the node serves. Use a real one for a real run. |
| `SMOKE_SCOPE` | `public` | `own` needs a node the gateway trusts; the compose node is not trusted. |
| `SMOKE_REQUIRE_REAL` | `1` | Fail early when the model answering is the test-only mock. |
| `SMOKE_AUTO_APPROVE` | `0` | `1` starts the mission with Auto-approve (needs `GATEWAY_AUTOPILOT_AUTO_APPROVE=true` on the gateway; the e2e cmd sets both) and also approves any change still waiting, as a fallback. **INSECURE - DEV ONLY**: throw-away stack and project only. Each approved tool and path is printed. |
| `SMOKE_AP_TIMEOUT_S` / `SMOKE_IMPROVE_TIMEOUT_S` | `1800` / `900` | Wait limits. |
| `SMOKE_MAX_CYCLES` | `6` | Cycle cap of the Autopilot mission (1 to 20). The quick eval tier uses `3`. |
| `SMOKE_FIXTURE` | `calc` | Eval suite task from `deploy/autopilot_evals.py` (`calc`, `off_by_one`, `two_files`, `slugify`, `two_bugs`); an unknown name stops the script. See [files/autopilot-evals.md](../files/autopilot-evals.md). |
| `SMOKE_SKIP_IMPROVE` | `0` | `1` skips the Auto Improve part (and its kill-switch step), for eval loops that measure only Autopilot. |
| `SMOKE_POOL_BUILD` | `0` | `1` builds the project's context pool before the mission (needs `GATEWAY_CONTEXT_POOL=true`) and checks the build; Autopilot work runs then start with the pool's top 5 hits ([features/embedding-retrieval.md](../features/embedding-retrieval.md)). |
| `SMOKE_EMBED_MODEL` | from `P2P_EMBED_MODEL`, empty | Embedding model for that build (a model tag, allow-listed); empty = keyword index only. Also checks that vectors were stored. |
| `SMOKE_OUT_DIR` | `/tmp/autopilot-e2e` | Evidence directory. |

## Run on the compose stack with a real model
The gateway needs `GATEWAY_EXEC=all`, `GATEWAY_WORKSPACE_SYNC=true`, `GATEWAY_WORKSPACE_TOOLS=true`, `GATEWAY_AGENT_RUNS=true`, `GATEWAY_AUTO_IMPROVE=true`, `GATEWAY_AUTOPILOT=true`, the `sandbox` profile, and `P2P_NODE_OLLAMA_URL` / `P2P_MODEL` pointing at a real Ollama:
```
python deploy/generate_env.py
set NODE_LANG=go  GATEWAY_NODE_REQUIRE_APPROVAL=false  GATEWAY_EXEC=all  P2P_NODE_MCP_NODE_PATH=/usr/local/bin/node
set GATEWAY_WORKSPACE_SYNC=true  GATEWAY_WORKSPACE_TOOLS=true  GATEWAY_AGENT_RUNS=true
set GATEWAY_AUTO_IMPROVE=true  GATEWAY_AUTOPILOT=true
set P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock  SANDBOX_TOOLKIT=dev-core-debian12
set P2P_NODE_OLLAMA_URL=http://host.docker.internal:11434  P2P_MODEL=qwen2.5:14b
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile autopilot run --rm --build -e SMOKE_AUTO_APPROVE=1 autopilot-e2e
```
The batch file `run-autopilot-e2e.cmd` (project files, `batch/`) does this on the PC and keeps the log in `logs\ap-*`. Run it with `SMOKE_AUTO_APPROVE=0` for a human-in-the-loop run: open the web app Experimental page and approve each change.

Real-model stacks also need `P2P_NODE_RAM_GB` large enough for the model (the compose default of 4 makes the gateway refuse a 14b model with `no_capacity`), and the host Ollama must be reachable from the container (on Windows set `OLLAMA_HOST=0.0.0.0` for Ollama if `host.docker.internal` does not reach it).

## Dependencies
Python standard library only. Test image `p2p-ai/node:dev` (copies the script). CVE check: no third-party package added; scanners were not run for this file.

## Limitations and troubleshooting

- **A check fails with `None` values (for example `chain_ok=None`) although the mission passed.** The script in the test image is not from the same commit as the gateway. With a real Ollama nothing else builds `p2p-ai/node:dev`, so an image left by another checkout is reused. Always start the script with `run --rm --build` (the service has its own `build` since 2026-11-11), or build it first with `docker compose ... --profile autopilot build autopilot-e2e`.
- A small model may not fix the bug within the 6-cycle cap; the script then reports FAIL with the mission state. That is a finding about the model, not the gateway: read `autopilot-events.json`.
- `tools_unsupported` on `read_file`/`write_file` while `run_tests` works: the node runs no workspace file tools; set `P2P_NODE_MCP_NODE_PATH=/usr/local/bin/node` (Go node image).
- `checks_unavailable_no_copy` / `tools_unsupported` pause: the node is not approved or holds no copy; check `GATEWAY_NODE_REQUIRE_APPROVAL=false` and the sandbox profile.
- `exec_not_allowed`: `GATEWAY_EXEC` is `off` or `admin` with a non-admin key.
- Proposals missing: the model did not return the strict JSON shape; see `improve-events.json` (`cycle_failed` with `bad_json` / `no_json`).

## Running on CPU with the bundled Ollama (`deploy/compose.ollama.yml`)

CPU-only inference of a 7b model takes minutes per answer, so a full Autopilot run can take 1 to 3 hours. Set `SMOKE_AP_TIMEOUT_S=7200` (or more) and bound any model warm-up: call it with a timeout (the PC script `run-autopilot-e2e9.cmd` kills a warm-up after 900 s and goes on, since the node loads the model on the first agent call). An unbounded `ollama run` warm-up once hung for an hour. An agent run that hits its own time limit (15 minutes at level 0, doubled per escalation) counts as a failed attempt, so slow hardware also uses up attempts faster; prefer a GPU or a 3b model for quick checks.

## Eval tiers (shorter PC runs)

Requested 2026-11-15: full eval rounds took 4 to 8 hours of PC time and the last ones gave little new signal. Keep the **same model** as earlier rounds (`qwen2.5-coder:7b`) so results stay comparable, and pick a tier from `TIERS` in `deploy/autopilot_evals.py`:

| Tier | Tasks | Settings | PC time (CPU, 7B) | Use for |
|---|---|---|---|---|
| `quick` | calc, two_files, inventory | `SMOKE_MAX_CYCLES=3`, `SMOKE_AP_TIMEOUT_S=1200` | about 45 min | every engine change; one sanity task plus the two tasks whose result flipped between rounds 5 and 8 |
| `standard` | all ten | `SMOKE_MAX_CYCLES=6`, `SMOKE_AP_TIMEOUT_S=3600` | 4 to 5 h | a milestone comparison with rounds 4 to 6 |

Why the quick settings: in rounds 5 to 8 a task the model had not fixed by cycle 3 was fixed later only a few times, and failing tasks used most of the PC time (25 to 55 minutes each at 6 cycles). With a 20-minute wait the mission stops itself after 15 minutes (`max_minutes`), and the gateway's final check (2026-11-15) still counts a fix the last run wrote.

Other ways to save time, in order of effect:
- **GPU instead of CPU, same model.** `deploy/compose.host-ollama.yml` points the node at the host's native Ollama (which uses the AMD GPU on Windows) through `ollama-guard`. Pull the same tag on the host (`ollama pull qwen2.5-coder:7b`). Answers are several times faster; note the change of hardware in the HistoryTest record, since timings are then not comparable with CPU rounds.
- **Build once.** Build the stack and the `autopilot-e2e` image once before the task loop, then use `run --rm` without `--build` per task.
- **One stack for all tasks**, as the batch scripts already do; never restart it between tasks.
- **Repeat only on a change.** Run the quick tier per change; repeat a task (two samples) only when its result flips.
