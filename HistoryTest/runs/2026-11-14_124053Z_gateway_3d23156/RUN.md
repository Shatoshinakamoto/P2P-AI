# 2026-11-14_124053Z_gateway_3d23156 — Go gateway full suite with -race, S1b merged with current main

- **Date (UTC) / duration:** 2026-11-14T12:40:53Z / 104.7 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 3d23156e177bd3d9c5071ebaaca0f9cdf16f2771 / claude/project-thread-wray30
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Main moved after the first S1b suite run; the merged branch head must stay green before the PR merges.

## How it was run

go vet ./... then go test -race -count=1 ./... in P2P-AI-Gateways/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 104.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3d23156e177b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_124053Z_gateway_3d23156`
