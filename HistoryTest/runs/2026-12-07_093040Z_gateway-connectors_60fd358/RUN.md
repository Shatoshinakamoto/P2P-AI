# 2026-12-07_093040Z_gateway-connectors_60fd358 — CN1 connectors: Go gateway full suite

- **Date (UTC) / duration:** 2026-12-07T09:30:40Z / 152.1 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 60fd358d / not recorded
- **Area / components under test:** gateway-connectors (unit test)
- **Machine:** cloud container

## What was tested and why

All Go gateway packages after adding connectors (catalog, sealed store, OAuth sign-in, routes)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 152.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `60fd358d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_093040Z_gateway-connectors_60fd358`
