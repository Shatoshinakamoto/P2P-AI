# 2026-11-17_032216Z_desktop_5c6ee41 — Desktop core and view after top models

- **Date (UTC) / duration:** 2026-11-17T03:22:16Z / 11.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5c6ee410160aee475d8aabda8747a5a01b0d73f7 / not recorded
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

cargo fmt check, clippy -D warnings, cargo test; npm test, tsc, build; UI smoke 36 checks incl. hostile model name

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5c6ee410160a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_032216Z_desktop_5c6ee41`
