# 2026-11-16_062728Z_desktop_a6fbd52 — Desktop core (24 tests incl. API keys) and view (8 tests), fmt and clippy

- **Date (UTC) / duration:** 2026-11-16T06:27:28Z / 7.8 s
- **Requested by / task or thread:** restructure thread: Gateway view API keys
- **Commit / branch / PR:** a6fbd5282396261933b17a43852ede5cfd4fa137 / not recorded
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Core: options list, join files, join issue, node approval client, API key client (new gateway_keys.rs). View: model tests incl. the key cap box. Checks a fresh checkout now has tests/data/test-ca.pem.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 7.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a6fbd5282396` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_062728Z_desktop_a6fbd52`
