# 2026-11-17_132635Z_tandemforge_b279d97 — TandemForge desktop: npm audit, lint and build with typescript-eslint 8 and vite 6

- **Date (UTC) / duration:** 2026-11-17T13:26:35Z / 8.9 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** b279d97 / TandemForge claude/project-thread-0kt5oi
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

apps/desktop after the dev-tooling upgrade: npm ci, npm audit --audit-level=high, eslint, tsc + i18n check + vite build

## How it was run

npm ci; npm audit --audit-level=high; npm run lint; npm run build

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 8.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `b279d97` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_132635Z_tandemforge_b279d97`
