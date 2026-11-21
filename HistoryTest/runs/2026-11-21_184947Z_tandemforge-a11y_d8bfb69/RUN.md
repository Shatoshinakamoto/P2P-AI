# 2026-11-21_184947Z_tandemforge-a11y_d8bfb69 — Accessibility audit of every page after R4

- **Date (UTC) / duration:** 2026-11-21T18:49:47Z / 80.4 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** d8bfb69 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-a11y (scan test)
- **Machine:** cloud container

## What was tested and why

Full R5 audit (17 pages x 2 themes) to show R4 kept 0 WCAG A/AA problems.

## How it was run

Backend on 127.0.0.1:8799 with the built UI (npm run build), in-memory database, demo seed, a temporary P2P-AI node folder, model warm-up off. node scripts/a11y.mjs --json results.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 34, failed 0, skipped 0 (packages); exit code 0; duration 80.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d8bfb69` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_184947Z_tandemforge-a11y_d8bfb69`
