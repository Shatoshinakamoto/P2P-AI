# 2026-12-07_122257Z_gateway_59cb2b7 — Go gateway: NEXUS receipts + chat memory (ADR-061)

- **Date (UTC) / duration:** 2026-12-07T12:22:57Z / 157.1 s
- **Requested by / task or thread:** claude-thread
- **Commit / branch / PR:** 59cb2b79402d4241c15ce25de0d64ea754da7c82 (plus uncommitted changes) / claude/project-thread-3srx2a
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet + all Go gateway packages incl. new nexus_receipts_test.go; API docs check

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 157.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `59cb2b79402d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_122257Z_gateway_59cb2b7`
