# 2026-11-10_073416Z_toolkits_1021254 — Toolkits e2e with real models, two compose projects in parallel

- **Date (UTC) / duration:** 2026-11-10T07:34:16Z / 651.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 1021254f1e68280b085d108267fd7b2aae1ff6ff / not recorded
- **Area / components under test:** toolkits (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Real-model toolkit e2e (agent run with task_add and approval) in two compose projects at once to save time: tka with qwen2.5:14b, tkb with qwen2.5:3b.

## How it was run

Windows PC, host Ollama, P2P_NODE_RAM_GB=64, compose projects tka and tkb built at the same time.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:21:06Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

tka 20/22: the agent run stayed 'running' and the task never reached the board. tkb 18/19: the node reported qwen2.5:14b only.

passed not counted, failed not counted, skipped not counted; duration 651.0 s.

## Failures and analysis

Test-setup fault: both projects build the same fixed image tags p2p-ai/*:dev, so one project ran the other's stale images (no step logs of #219 in the output). Lesson: never build two compose projects in parallel. Rerun in the tk run passed.

## Verdict: fail

Checks failed because of the harness, not the product; kept as a fail record of that run.

## How to reproduce

Check out commit `1021254f1e68` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tka/tka-clone.log`: log of the run
- `logs/tka/tka-done.txt`: log of the run
- `logs/tka/tka-e2e.log`: log of the run
- `logs/tka/tka-env.log`: log of the run
- `logs/tka/tka-hash.txt`: log of the run
- `logs/tka/tka-images.txt`: log of the run
- `logs/tka/tka-pull.log`: log of the run
- `logs/tka/tka-sha.txt`: log of the run
- `logs/tka/tka-stack.log`: log of the run
- `logs/tka/tka-up.log`: log of the run
- `logs/tka/tkb-clone.log`: log of the run
- `logs/tka/tkb-done.txt`: log of the run
- `logs/tka/tkb-e2e.log`: log of the run
- `logs/tka/tkb-env.log`: log of the run
- `logs/tka/tkb-hash.txt`: log of the run
- `logs/tka/tkb-images.txt`: log of the run
- `logs/tka/tkb-pull.log`: log of the run
- `logs/tka/tkb-sha.txt`: log of the run
- `logs/tka/tkb-stack.log`: log of the run
- `logs/tka/tkb-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_073416Z_toolkits_1021254`
