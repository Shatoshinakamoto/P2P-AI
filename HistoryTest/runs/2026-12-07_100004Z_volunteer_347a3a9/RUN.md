# 2026-12-07_100004Z_volunteer_347a3a9 — Setup: NAT-ed extra upstreams (ADR-039 follow-up)

- **Date (UTC) / duration:** 2026-12-07T10:00:04Z / 11.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 347a3a910ff5d1f1399ebba64f5d6a705812c1bd / not recorded
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

test_volunteer_upstreams.py (test_nat_upstreams and updated refusals), test_volunteer_options.py, volunteer_options.py check, check_api_docs.py

## How it was run

python3 -I scripts/test_volunteer_upstreams.py; python3 -I scripts/test_volunteer_options.py; python3 -I scripts/volunteer_options.py check; python3 scripts/check_api_docs.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 30, failed 0, skipped 0 (tests); exit code 0; duration 11.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `347a3a910ff5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_100004Z_volunteer_347a3a9`
