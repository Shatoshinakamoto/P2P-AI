# 2026-11-17_085404Z_decentralized-protocol_dbacfaa — Protocol library tests with the connect-time address check

- **Date (UTC) / duration:** 2026-11-17T08:54:04Z / 1.4 s
- **Requested by / task or thread:** Sweep open security to-dos
- **Commit / branch / PR:** dbacfaadf5286d3b268a2361cb7e3cd3911af763 / claude/project-thread-1x3ij1
- **Area / components under test:** decentralized-protocol (unit test)
- **Machine:** cloud container

## What was tested and why

connectLookup and addressBlocked (DNS rebinding, CWE-918/CWE-367): blocked and allowed address lists, the lookup refusing localhost in both lookup modes, and a real request that never reaches a local listener.

## How it was run

npm ci; npm test (tsc + node --test)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 0 (packages); exit code 0; duration 1.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `dbacfaadf528` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085404Z_decentralized-protocol_dbacfaa`
