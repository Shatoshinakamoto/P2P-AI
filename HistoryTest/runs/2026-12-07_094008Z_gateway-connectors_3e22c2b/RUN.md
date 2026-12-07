# 2026-12-07_094008Z_gateway-connectors_3e22c2b — CN1 after merging main: connector + schema tests

- **Date (UTC) / duration:** 2026-12-07T09:40:08Z / 18.3 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 3e22c2be / not recorded
- **Area / components under test:** gateway-connectors (unit test)
- **Machine:** cloud container

## What was tested and why

Connector tests and config schema test re-run after merging main (PRs 686-691)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (tests); exit code 0; duration 18.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3e22c2be` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_094008Z_gateway-connectors_3e22c2b`
