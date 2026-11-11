# 2026-11-11_192107Z_selftrain_38347ab — Idle evaluation end to end: real Go gateway with the real Python node

- **Date (UTC) / duration:** 2026-11-11T19:21:07Z / 76.3 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 38347abde8b6c540815f8749524644b21991927d / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/selftrain_e2e.py --node python: a real Go gateway process and a real Python node process with a mock Ollama. Checks that the Python node opts in, reports idle, receives an eval_job from the idle-eval coordinator, answers it, and that a node that is not opted in or not idle gets nothing: the same checks as with the Go node.

## How it was run

Gateway built from this commit (go build), Python node started with python3 -m p2pnode from the working tree, loopback only, throw-away keys and data folder, no real model.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 76.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `38347abde8b6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192107Z_selftrain_38347ab`
