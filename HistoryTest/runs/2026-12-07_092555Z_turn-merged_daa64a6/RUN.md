# 2026-12-07_092555Z_turn-merged_daa64a6 — Operator-run TURN on main 4e8d90cc (after PR 687): node, gateway and desktop tests

- **Date (UTC) / duration:** 2026-12-07T09:25:55Z / 246.1 s
- **Requested by / task or thread:** Claude (TURN thread)
- **Commit / branch / PR:** daa64a6d458c523550c981a02a0ad57505da6196 / PR 688
- **Area / components under test:** turn-merged (unit test)
- **Machine:** cloud container

## What was tested and why

The TURN change merged with main at 4e8d90cc

## How it was run

bash run.sh <repo> (same script as 2026-12-07_091427Z_turn_97fd410)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 246.1 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_092555Z_turn-merged_daa64a6`
