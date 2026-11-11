# 2026-11-11_194627Z_selftrain_2d18b56 — Idle evaluation end to end: real Go gateway with the real typescript node

- **Date (UTC) / duration:** 2026-11-11T19:46:27Z / 73.6 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 2d18b5658579dcc718485d2e548b042821ba6d2e / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/selftrain_e2e.py --node typescript: a real Go gateway process and a real typescript node process with a mock Ollama. The node opts in, reports idle after the settling period, receives one signed eval_job from the idle-eval coordinator and answers it; the gateway grades and stores one score row; the admin pause switch works. Run for all three node languages because the script gained the typescript branch in this change.

## How it was run

Gateway built from this commit (go build); the node built or started from the working tree (typescript: compiled into the work folder with the compiler from npm ci); loopback only, throw-away keys and data folder, no real model.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 73.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2d18b5658579` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_194627Z_selftrain_2d18b56`
