# 2026-11-21_205939Z_tandemforge-connected-apps-ui_0a89a60 — TandemForge I7 Connected apps click-through and WCAG scan

- **Date (UTC) / duration:** 2026-11-21T20:59:39Z / 4.9 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 0a89a60 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-connected-apps-ui (e2e test)
- **Machine:** cloud container

## What was tested and why

Settings > Connected apps: connect an app, the code shown once with Copy and Hide, the app listed without its code, disconnect; axe WCAG 2.2 A/AA scan in dark and light themes. The screenshot blanks the code.

## How it was run

Backend server.py with an in-memory seeded database on 127.0.0.1:8799 serving the built UI; Playwright Chromium runs capps-ui.mjs (saved under artifacts).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 0; exit code 0; duration 4.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0a89a60` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/capps-ui.mjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/output/connected-apps.png`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_205939Z_tandemforge-connected-apps-ui_0a89a60`
