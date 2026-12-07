# 2026-12-07_203735Z_desktop-ui_0d317bb — Desktop UI smoke with operator statistics (ADR-026 5b)

- **Date (UTC) / duration:** 2026-12-07T20:37:35Z / 87.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 0d317bba63a50dac3f4e9482f95986d6ae0528df / claude/project-thread-s9djwn
- **Area / components under test:** desktop-ui (e2e test)
- **Machine:** cloud container

## What was tested and why

TypeScript check, fresh vite build and the Playwright UI smoke (both colour schemes) incl. the new Connectivity checks

## How it was run

npm run build && npm run ui-smoke in P2P-AI-Desktop/app

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 87.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0d317bba63a5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_203735Z_desktop-ui_0d317bb`
