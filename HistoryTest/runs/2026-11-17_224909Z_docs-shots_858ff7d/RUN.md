# 2026-11-17_224909Z_docs-shots_858ff7d — Website documentation screenshots (13) from the production build in simulation mode

- **Date (UTC) / duration:** 2026-11-17T22:49:09Z / 20.3 s
- **Requested by / task or thread:** Write docs and README with screenshots
- **Commit / branch / PR:** 858ff7de94fc811fd36afa516d7701960411217e (plus uncommitted changes) / claude/project-thread-fudnju
- **Area / components under test:** docs-shots (e2e test)
- **Machine:** cloud container

## What was tested and why

Retakes the website's user and admin pages for docs/user-guide.md and README.md: sign-in with a random bootstrap admin, one chat answer from the simulation engine, one sample project, then each page. A failure stops the run.

## How it was run

npm ci --ignore-scripts && npx next build in P2P-AI-Web/TypeScript, then node scripts/docs-shots.mjs with CHROMIUM_PATH set to the image's preinstalled Chromium (the local Playwright's browser is not downloaded). next start on 127.0.0.1:3123, ENGINE_MODE=simulated, throwaway SQLite deleted at the end.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed not counted, skipped not counted; exit code 0; duration 20.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Web/TypeScript && npm ci --ignore-scripts && npx next build && CHROMIUM_PATH=/path/to/chromium node scripts/docs-shots.mjs

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_224909Z_docs-shots_858ff7d`
