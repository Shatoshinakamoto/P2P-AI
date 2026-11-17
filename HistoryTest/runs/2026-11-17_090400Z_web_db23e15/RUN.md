# 2026-11-17_090400Z_web_db23e15 — npm audit of the web app after the Next.js bump

- **Date (UTC) / duration:** 2026-11-17T09:04:00Z / 0.4 s
- **Requested by / task or thread:** Sweep open security to-dos
- **Commit / branch / PR:** db23e15007d3ac77200ecd8f787c9cc1ac76648e / claude/project-thread-1x3ij1
- **Area / components under test:** web (scan test)
- **Machine:** cloud container

## What was tested and why

Production dependencies: the build had flagged next 16.4.3 (GHSA-mfr8-8qww-v76h, moderate, 16.3.0-16.4.4).

## How it was run

npm audit --omit=dev

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `db23e15007d3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090400Z_web_db23e15`
