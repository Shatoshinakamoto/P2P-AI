# 2026-12-07_094714Z_volunteer_4096583 — Setup: --master-root-keys and the options catalogue (re-run)

- **Date (UTC) / duration:** 2026-12-07T09:47:14Z / 7.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 4096583b9bb5d262b37ce8c2fe5061cdff3eb361 / not recorded
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

test_volunteer_upstreams.py, test_volunteer_options.py and volunteer_options.py check after the root_keys_re fix

## How it was run

python3 -I scripts/test_volunteer_upstreams.py; python3 -I scripts/test_volunteer_options.py; python3 -I scripts/volunteer_options.py check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 28, failed 1, skipped 0 (tests); exit code 1; duration 7.6 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `4096583b9bb5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_094714Z_volunteer_4096583`
