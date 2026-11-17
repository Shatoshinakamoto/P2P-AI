# 2026-11-17_091615Z_node-python_5bb4573 — Python node delta against the real Go gateway (no tools, regression)

- **Date (UTC) / duration:** 2026-11-17T09:16:15Z / 6.0 s
- **Requested by / task or thread:** tandemforge-client-thread
- **Commit / branch / PR:** 5bb4573f9cfe74db0281fcd981c2de1deb3e264c / claude/project-thread-c44h2m
- **Area / components under test:** node-python (e2e test)
- **Machine:** cloud container

## What was tested and why

python_node_delta_e2e.py without --tools still passes after the tools_v1 change.

## How it was run

As the --tools run, without mcp_host.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 6.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5bb4573f9cfe` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091615Z_node-python_5bb4573`
