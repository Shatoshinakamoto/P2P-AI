# 2026-11-17_224837Z_docs-shots_858ff7d — Desktop app documentation screenshots (27) from the built view with the ui-smoke mock

- **Date (UTC) / duration:** 2026-11-17T22:48:37Z / 22.4 s
- **Requested by / task or thread:** Write docs and README with screenshots
- **Commit / branch / PR:** 858ff7de94fc811fd36afa516d7701960411217e (plus uncommitted changes) / claude/project-thread-fudnju
- **Area / components under test:** docs-shots (e2e test)
- **Machine:** cloud container

## What was tested and why

Retakes every desktop-app page for docs/user-guide.md and README.md. Each page must load and every button the script clicks must exist; a failure stops the run.

## How it was run

npm ci --ignore-scripts && npm run build in P2P-AI-Desktop/app, then node tests/docs-shots.mjs (headless Chromium, 1280x860, light and dark, CSP from tauri.conf.json).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 22.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci --ignore-scripts && npm run build && node tests/docs-shots.mjs

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_224837Z_docs-shots_858ff7d`
