# 2026-11-17_201348Z_node-go_93d41c3 — Windows PC round 3: --preserve-symlinks fix

- **Date (UTC) / duration:** 2026-11-17T20:13:48Z / not recorded
- **Requested by / task or thread:** security to-do sweep: Windows toolkit isolation
- **Commit / branch / PR:** 93d41c3 / claude/project-thread-1x3ij1 (test harness at 787ab819)
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Recheck after starting node.exe with --preserve-symlinks(-main).

## How it was run

go vet, AppContainer tests, ToolHost|Workspace tests, then five packages; output relayed as text.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

26 PASS, 0 FAIL in ToolHost|Workspace; every toolkit network isolated true.

passed 26, failed 0, skipped not counted.

## Failures and analysis

Partial: handshake-refused toolkits under auto were retried once without isolation (fixed in 787ab81). TestHistoryFileBoundsLinksAndDrop fails as on main (not this change).

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `93d41c3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_201348Z_node-go_93d41c3`
