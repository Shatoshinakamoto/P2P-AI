# 2026-12-07_093203Z_directory_b66f953 — Directory rendezvous with phase 7 TURN fields

- **Date (UTC) / duration:** 2026-12-07T09:32:03Z / 5.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** b66f953ba298955764d44265ad54369082f4e45f / not recorded
- **Area / components under test:** directory (unit test)
- **Machine:** cloud container

## What was tested and why

decentralized/directory suite incl. new TURN connect test (pass-through + 8 refusals)

## How it was run

npm test in decentralized/directory

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 35, failed 0, skipped 0 (packages); exit code 0; duration 5.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b66f953ba298` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_093203Z_directory_b66f953`
