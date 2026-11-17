# 2026-11-17_200500Z_node-go_c45565d — Windows PC round 2: AppContainer tests after the error 203 fix

- **Date (UTC) / duration:** 2026-11-17T20:05:00Z / not recorded
- **Requested by / task or thread:** security to-do sweep: Windows toolkit isolation
- **Commit / branch / PR:** c45565d / claude/project-thread-1x3ij1 (test harness at 787ab819)
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Recheck after passing the folder variables and making the node.exe grant best effort.

## How it was run

go vet and go test -run of the AppContainer, supervision and ToolHost|Workspace tests; output relayed as text.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Raw contained child passes all negative checks (no loopback, internet, outside file or child process); Node.js toolkit fails to start.

passed 1, failed 1, skipped not counted.

## Failures and analysis

TestToolHostAppContainerRequired: Node.js module loader lstat of C:\ refused (EPERM) inside the AppContainer.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `c45565d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_200500Z_node-go_c45565d`
