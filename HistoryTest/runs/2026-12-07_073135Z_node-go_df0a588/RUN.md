# 2026-12-07_073135Z_node-go_df0a588 — Go node vet + tests with the NEXUS inject relay

- **Date (UTC) / duration:** 2026-12-07T07:31:35Z / 46.2 s
- **Requested by / task or thread:** ADR-039 M9/M10 thread
- **Commit / branch / PR:** df0a5889c7dddbcf852815ed46174949d69ddab8 / claude/project-thread-bfm2wz
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go node, including nexus_inject_test.go (inject_job command, session allow-list, nexus_inject only to nexus-proxy)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 46.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `df0a5889c7dd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_073135Z_node-go_df0a588`
