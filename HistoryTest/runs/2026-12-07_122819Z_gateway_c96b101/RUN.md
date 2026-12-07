# 2026-12-07_122819Z_gateway_c96b101 — Go gateway after merging main (PR 707): ADR-061

- **Date (UTC) / duration:** 2026-12-07T12:28:19Z / 177.0 s
- **Requested by / task or thread:** claude-thread
- **Commit / branch / PR:** c96b1012bd7c35dc561ab55ea624b41e97cf3966 / claude/project-thread-3srx2a
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet + all Go gateway packages after merging origin/main into the ADR-061 branch

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 177.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c96b1012bd7c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_122819Z_gateway_c96b101`
