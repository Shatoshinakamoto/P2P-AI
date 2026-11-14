# 2026-11-14_122856Z_selftrain_9cfee57 — selftrain_e2e default (mock) mode after the real-model change, Go node

- **Date (UTC) / duration:** 2026-11-14T12:28:56Z / 71.3 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 9cfee573e105ff28f2e778f79577e801d928e962 / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

Regression: the default mock mode must still pass all 18 checks after --ollama-url/--model were added.

## How it was run

python3 scripts/selftrain_e2e.py (Go gateway, Go node, mock Ollama on loopback).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 71.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9cfee573e105` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_122856Z_selftrain_9cfee57`
