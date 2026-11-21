# 2026-11-21_180855Z_desktop_c945cf1 — Desktop core tests after merging main into #609 (engine + master/STUN keys)

- **Date (UTC) / duration:** 2026-11-21T18:08:55Z / 1.2 s
- **Requested by / task or thread:** Housekeeper
- **Commit / branch / PR:** c945cf16d0b772ab05b1a31c2b01387441a25ba9 (plus uncommitted changes) / #609 merge of main
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Merging main (ADR-032 master/STUN .env keys) into #609 (container engine key) conflicted in current.rs MAP and current_setup.rs; resolved by keeping both. This checks both read-back tests and the rest of desktop core.

## How it was run

cargo test --offline in P2P-AI-Desktop/core

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c945cf16d0b7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_180855Z_desktop_c945cf1`
