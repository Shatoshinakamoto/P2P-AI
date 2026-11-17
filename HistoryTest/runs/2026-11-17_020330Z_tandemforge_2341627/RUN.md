# 2026-11-17_020330Z_tandemforge_2341627 — Desktop UI smoke test, all 16 pages incl. P2P-AI node

- **Date (UTC) / duration:** 2026-11-17T02:03:30Z / 40.9 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 2341627 / tandemforge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

Every page loads with no page error, console error or failed API call

## How it was run

apps/desktop/scripts/smoke.mjs against the backend serving the built UI

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (packages); exit code 0; duration 40.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2341627` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_020330Z_tandemforge_2341627`
