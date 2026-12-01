# 2026-12-01_070721Z_node-compat_ba4a8cc — Deprecated node parsers (TS, Python, Rust discovery) after ADR-039 M0

- **Date (UTC) / duration:** 2026-12-01T07:07:21Z / 17.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ba4a8ccdd169e46bbd08724cf7d689656ecce2e2 / not recorded
- **Area / components under test:** node-compat (unit test)
- **Machine:** cloud container

## What was tested and why

minimal compat: accept role gateway + sandbox_os; C++ not built (ADR-034)

## How it was run

npm test (TS), pytest test_discovery.py, cargo test --test discovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 343, failed 0, skipped 0 (packages); exit code 0; duration 17.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ba4a8ccdd169` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_070721Z_node-compat_ba4a8cc`
