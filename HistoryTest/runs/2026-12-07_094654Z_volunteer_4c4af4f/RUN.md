# 2026-12-07_094654Z_volunteer_4c4af4f — Setup: --master-root-keys and the options catalogue (ADR-039 follow-up)

- **Date (UTC) / duration:** 2026-12-07T09:46:54Z / 7.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 4c4af4f4ca9f129bf705a73503b579923abd0407 / not recorded
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

test_volunteer_upstreams.py (auto-orch pick config gets master_root_keys, .env P2P_MASTER_ROOT_KEYS, malformed keys refused), test_volunteer_options.py and volunteer_options.py check

## How it was run

python3 -I scripts/test_volunteer_upstreams.py; python3 -I scripts/test_volunteer_options.py; python3 -I scripts/volunteer_options.py check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 28, failed 1, skipped 0 (tests); exit code 1; duration 7.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `4c4af4f4ca9f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_094654Z_volunteer_4c4af4f`
