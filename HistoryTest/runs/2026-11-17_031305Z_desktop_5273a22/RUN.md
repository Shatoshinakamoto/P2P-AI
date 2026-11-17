# 2026-11-17_031305Z_desktop_5273a22 — Rebalance and node states: core tests, clippy, view tests, UI smoke

- **Date (UTC) / duration:** 2026-11-17T03:13:05Z / 11.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5273a22976b5519abce14f71ed77a73dabff0c48 / not recorded
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

cargo test and clippy -D warnings of p2p-desktop-core incl. control.rs; npm test, tsc, build; UI smoke 36 checks incl. Cancel-then-confirm for Rebalance and Drain

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5273a22976b5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_031305Z_desktop_5273a22`
