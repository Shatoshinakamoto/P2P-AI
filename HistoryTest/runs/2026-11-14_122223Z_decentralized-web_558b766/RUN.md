# 2026-11-14_122223Z_decentralized-web_558b766 — Project pins: web unit tests

- **Date (UTC) / duration:** 2026-11-14T12:22:23Z / 4.3 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 558b76612516e02b507a390adde738ea2668ba95 / not recorded
- **Area / components under test:** decentralized-web (unit test)
- **Machine:** cloud container

## What was tested and why

Web suite incl. the Project pins control (shown only with the pool on, pin sent through the gateway, names as text)

## How it was run

npx vitest run in decentralized/web

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `558b76612516` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_122223Z_decentralized-web_558b766`
