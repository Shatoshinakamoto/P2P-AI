# 2026-12-07_100021Z_volunteer_347a3a9 — All volunteer setup suites after the NAT-ed upstreams change

- **Date (UTC) / duration:** 2026-12-07T10:00:21Z / 62.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 347a3a910ff5d1f1399ebba64f5d6a705812c1bd / not recorded
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

every scripts/test_volunteer_*.py

## How it was run

for f in scripts/test_volunteer_*.py; do python3 -I $f; done

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 135, failed 0, skipped 6 (tests); exit code 0; duration 62.8 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_100021Z_volunteer_347a3a9`
