# 2026-11-14_190057Z_selftrain_77da3b1 — selftrain_e2e with the fixed mock, Go node

- **Date (UTC) / duration:** 2026-11-14T19:00:57Z / 71.6 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 77da3b1fab9d48f6073c49e5d20ca8a81d465786 / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

Before the fix every native e2e timed out on 'waiting for: mock Ollama'; after it the default check must pass.

## How it was run

python3 scripts/selftrain_e2e.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 18, failed 0, skipped not counted; exit code 0; duration 71.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `77da3b1fab9d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_190057Z_selftrain_77da3b1`
