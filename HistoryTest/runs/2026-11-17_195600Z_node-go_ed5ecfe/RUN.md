# 2026-11-17_195600Z_node-go_ed5ecfe — Windows PC round 1: AppContainer launcher, go test ./...

- **Date (UTC) / duration:** 2026-11-17T19:56:00Z / not recorded
- **Requested by / task or thread:** security to-do sweep: Windows toolkit isolation
- **Commit / branch / PR:** ed5ecfe / claude/project-thread-1x3ij1 (test harness at 787ab819)
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

First Windows run of the AppContainer launcher for the workspace toolkit.

## How it was run

go test ./... in P2P-AI-Nodes/Go on a fresh clone, run through Remote Control; output relayed as text (excerpt only).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

7 of 9 packages ok; cmd/p2preach and internal/node failed.

passed 7, failed 2, skipped not counted.

## Failures and analysis

startContained error 203 (missing TEMP/TMP/LOCALAPPDATA in the environment block); grant on node.exe under Program Files error 5. Pre-existing on main 5343372: p2preach TestRelayCommandArguments timeout and TestHistoryFileBoundsLinksAndDrop mode check.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `ed5ecfe` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_195600Z_node-go_ed5ecfe`
