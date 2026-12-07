# 2026-12-07_052239Z_directory_54e0327 — Directory operator identity, per-person caps and rate-limit switch (NR-16, NR-17)

- **Date (UTC) / duration:** 2026-12-07T05:22:39Z / 4.9 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 54e0327f81f8625fce95026d6fb54d0c375706c6 (plus uncommitted changes) / not recorded
- **Area / components under test:** directory (unit test)
- **Machine:** cloud container

## What was tested and why

decentralized/directory npm test: 33 tests incl. 7 new operator tests (Go vector, forged/replayed/expired tokens, per-person gateway and Dev-Orchestrator caps, DIRECTORY_RATE_LIMITS=off, HTTP)

## How it was run

npm ci; npm test (tsc + node --test)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 33, failed 0, skipped 0 (packages); exit code 0; duration 4.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd decentralized/directory && npm ci && npm test

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_052239Z_directory_54e0327`
