# 2026-11-12_001655Z_selftrain_a7228ca — Idle evaluation end to end: real Go gateway with the real Go node (regression after adding --node rust)

- **Date (UTC) / duration:** 2026-11-12T00:16:55Z / 76.5 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** a7228cac6a15e873d317a3389f397e629cd453b1 / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/selftrain_e2e.py gained a --node rust branch; this run checks that the default path (real Go gateway with the real Go node, mock Ollama) still passes all checks.

## How it was run

python3 scripts/selftrain_e2e.py (default --node go), native processes on loopback, idle_after_s 60. No real model.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 76.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a7228cac6a15` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_001655Z_selftrain_a7228ca`
