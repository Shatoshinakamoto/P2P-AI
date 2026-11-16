# 2026-11-15_191716Z_desktop_7854b1a — Retest after merging main into PR 497

- **Date (UTC) / duration:** 2026-11-15T19:17:16Z / 2.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 7854b1a3e6436e42427452918c0d9d2bc7e62aab / #497
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

After merging main (a8fa5b2e: job limits, backend breaker) into the desktop branch, the desktop core, the Go node and the hardware-profile tests still pass.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 2.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7854b1a3e643` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_191716Z_desktop_7854b1a`
