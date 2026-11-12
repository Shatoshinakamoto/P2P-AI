# 2026-11-12_100400Z_toolkits_a3417ab — Real-model toolkit checks and dev-core bundle run (round rd10)

- **Date (UTC) / duration:** 2026-11-12T10:04:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** a3417ab / not recorded
- **Area / components under test:** toolkits (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

find_definition, workspace_diff, lookup_docs (python found; go on dev-core must answer missing), bundles list, and an agent run with bundle dev-core using a real model.

## How it was run

Go-node stack rd10tk with sandbox profile, qwen2.5-coder:7b on host Ollama, rd10_extra.py waits for the model, throw-away key, approvals auto-approved on the throw-away stack.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T10:18:51Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

18/18 checks passed. The model called run_tests (approved, completed) and fixed calc.py (a + b). run view shows bundle dev-core.

passed 18, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all checks passed; closes the rd9 gaps (no_capacity, weak run_tests check, cargo log path)

## How to reproduce

Check out commit `a3417ab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tk/rd10-extra.log`: log of the run
- `logs/tk/rd10-stack.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_100400Z_toolkits_a3417ab`
