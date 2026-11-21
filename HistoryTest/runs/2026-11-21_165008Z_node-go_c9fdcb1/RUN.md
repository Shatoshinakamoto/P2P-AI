# 2026-11-21_165008Z_node-go_c9fdcb1 — Go node package incl. file history vectors

- **Date (UTC) / duration:** 2026-11-21T16:50:08Z / 34.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c9fdcb119d613876f3ecc63129576d1c540123a8 / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Python node file history (NODE-SPEC 9.2, GET /changes) plus shared file_history vectors (Go checks the new vectors)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 34.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c9fdcb119d61` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_165008Z_node-go_c9fdcb1`
