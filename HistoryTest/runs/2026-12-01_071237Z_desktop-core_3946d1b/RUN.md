# 2026-12-01_071237Z_desktop-core_3946d1b — E1b desktop core tests (options.json with the nexus option, bundled setup list)

- **Date (UTC) / duration:** 2026-12-01T07:12:37Z / 1.9 s
- **Requested by / task or thread:** Nexus runtime thread, ADR-038 E1
- **Commit / branch / PR:** 3946d1b9228bf6564fe8c3e01437f8853a9c4245 / PR 648
- **Area / components under test:** desktop-core (unit test)
- **Machine:** cloud container

## What was tested and why

P2P-AI-Desktop/core cargo tests: options.json parsing and validation (now with the nexus option the desktop shows as a checkbox), read-back of overlays from COMPOSE_FILE, embedded setup bundle list.

## How it was run

cd P2P-AI-Desktop/core && cargo test

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/core && cargo test

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_071237Z_desktop-core_3946d1b`
