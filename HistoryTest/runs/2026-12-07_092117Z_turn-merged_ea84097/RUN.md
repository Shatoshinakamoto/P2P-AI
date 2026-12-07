# 2026-12-07_092117Z_turn-merged_ea84097 — Operator-run TURN after merging main (PR 686 and NR-8): node, gateway and desktop tests

- **Date (UTC) / duration:** 2026-12-07T09:21:17Z / 220.0 s
- **Requested by / task or thread:** Claude (TURN thread)
- **Commit / branch / PR:** ea84097b3d73b7f41634d61287e829d87972f609 / claude/project-thread-td7ao6
- **Area / components under test:** turn-merged (unit test)
- **Machine:** cloud container

## What was tested and why

The TURN change on top of main at 7cc91d4d

## How it was run

bash run.sh <repo> (same script as 2026-12-07_091427Z_turn_97fd410)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 220.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash run.sh $PWD from the repository root (script in command.txt)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_092117Z_turn-merged_ea84097`
