# 2026-11-17_085241Z_release_13b1bc5-2 — Licence gate: desktop app

- **Date (UTC) / duration:** 2026-11-17T08:52:41Z / 1.8 s
- **Requested by / task or thread:** ship-signed-installers
- **Commit / branch / PR:** 13b1bc570320c611f33f7c71a0b31f0da46922f6 / claude/project-thread-mf0qoc
- **Area / components under test:** release (scan test)
- **Machine:** cloud container

## What was tested and why

Deny-by-default licence allow-list over 379 shipped crates and npm packages; notices file current

## How it was run

npm ci + cargo fetch --locked, then third_party_notices.py --check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed not counted, skipped not counted; exit code 0; duration 1.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `13b1bc570320` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085241Z_release_13b1bc5-2`
