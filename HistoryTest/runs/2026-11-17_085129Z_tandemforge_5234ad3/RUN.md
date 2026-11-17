# 2026-11-17_085129Z_tandemforge_5234ad3 — TandemForge suite after syncing the embedded node to P2P-AI 7d7ef72 (delta_v1)

- **Date (UTC) / duration:** 2026-11-17T08:51:29Z / 124.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5234ad3 / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

All TandemForge Python tests, including the vendored-node hash check, with p2pnode synced to P2P-AI 7d7ef72.

## How it was run

scripts/sync_p2pnode.py --check; pytest -q in packages/python

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 124.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5234ad3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085129Z_tandemforge_5234ad3`
