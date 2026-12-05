# 2026-12-05_195839Z_node-ts_50c0b20 — NR-9: TypeScript node advertises engines

- **Date (UTC) / duration:** 2026-12-05T19:58:39Z / 14.9 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 50c0b2013ebfe01cccb42f8acf037ff620b7e674 / not recorded
- **Area / components under test:** node-ts (unit test)
- **Machine:** cloud container

## What was tested and why

TypeScript node full test script (tsc + node --test) incl. the new engines assertion

## How it was run

npm ci from the lockfile, then npm test

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 343, failed 0, skipped 0 (packages); exit code 0; duration 14.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/TypeScript && npm ci && npm test

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_195839Z_node-ts_50c0b20`
