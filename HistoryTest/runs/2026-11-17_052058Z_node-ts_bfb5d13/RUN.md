# 2026-11-17_052058Z_node-ts_bfb5d13 — TypeScript node suite with client_access parsing

- **Date (UTC) / duration:** 2026-11-17T05:20:58Z / 15.1 s
- **Requested by / task or thread:** client-discovery-C1
- **Commit / branch / PR:** bfb5d13f135d61628707b337b5386f7e4420b6ac (plus uncommitted changes) / claude/project-thread-c44h2m
- **Area / components under test:** node-ts (unit test)
- **Machine:** cloud container

## What was tested and why

Whole TypeScript node suite (the protocol copy must equal the reference).

## How it was run

npm test.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 327, failed 0, skipped 0 (packages); exit code 0; duration 15.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bfb5d13f135d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_052058Z_node-ts_bfb5d13`
