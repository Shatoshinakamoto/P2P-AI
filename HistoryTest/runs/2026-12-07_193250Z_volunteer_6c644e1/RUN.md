# 2026-12-07_193250Z_volunteer_6c644e1 — NR-18 setup options --operator-issuer/--operator-audience + options catalogue

- **Date (UTC) / duration:** 2026-12-07T19:32:50Z / 2.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 6c644e1b1f64d1a676264261cb4cd13058a1a20a (plus uncommitted changes) / not recorded
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/volunteer setup.sh operator flags (settings + refusals), options.json check and the catalogue tests

## How it was run

python3 scripts/test_volunteer_join.py; python3 scripts/volunteer_options.py check; pytest scripts/test_volunteer_options.py; setup_bundle.py check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (tests); exit code 1; duration 2.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `6c644e1b1f64` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_193250Z_volunteer_6c644e1`
