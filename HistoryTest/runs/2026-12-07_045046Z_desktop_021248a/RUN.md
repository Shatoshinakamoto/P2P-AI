# 2026-12-07_045046Z_desktop_021248a — PR 661 after merging main 4067a45c: bundle check, core cargo test, app tests + ui-smoke

- **Date (UTC) / duration:** 2026-12-07T04:50:46Z / 99.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 021248a1cae1e66b81fddcbdab84774966db984b / PR 661
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

setup_bundle check, core cargo test, desktop app npm test and ui-smoke after merging main again

## How it was run

cloud Linux

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 46, failed 0, skipped 0 (packages); exit code 0; duration 99.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `021248a1cae1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_045046Z_desktop_021248a`
