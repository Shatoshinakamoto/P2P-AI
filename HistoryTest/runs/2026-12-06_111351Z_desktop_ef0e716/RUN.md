# 2026-12-06_111351Z_desktop_ef0e716 — Hardware gating of setup options (cloud)

- **Date (UTC) / duration:** 2026-12-06T11:13:51Z / 8.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ef0e716029874df22cd9b1ede6800668f83c83cc / claude/project-thread-hzfols
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Core hardware.rs (probe parsers, shortfalls, check_request, list validation), options.json hardware entries, view rules in model.ts (shortfalls, fitToHardware, toRequest drops), shell clippy.

## How it was run

bash hwgate.sh <repo>: volunteer_options check, setup_bundle check, core cargo test, tsc + npm test, shell cargo clippy

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 8.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash /tmp/hwgate.sh . (script body in command.txt)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_111351Z_desktop_ef0e716`
