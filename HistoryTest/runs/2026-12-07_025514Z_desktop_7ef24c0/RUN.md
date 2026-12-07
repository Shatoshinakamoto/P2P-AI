# 2026-12-07_025514Z_desktop_7ef24c0 — PR 661 after merging main: desktop unit tests + ui-smoke

- **Date (UTC) / duration:** 2026-12-07T02:55:14Z / 85.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 7ef24c00617454d356cbcd04c76835baf64b3378 / PR 661
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Desktop app unit tests and the 78-case ui-smoke after merging main (#664, desktop licence store) into the hardware gating branch

## How it was run

cloud Linux, npm ci then npm test and npm run ui-smoke in P2P-AI-Desktop/app

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 46, failed 0, skipped 0 (packages); exit code 0; duration 85.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7ef24c006174` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_025514Z_desktop_7ef24c0`
