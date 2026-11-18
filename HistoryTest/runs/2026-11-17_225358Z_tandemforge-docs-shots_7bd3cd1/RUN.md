# 2026-11-17_225358Z_tandemforge-docs-shots_7bd3cd1 — TandemForge documentation screenshots (18) from the demo backend

- **Date (UTC) / duration:** 2026-11-17T22:53:58Z / 24.1 s
- **Requested by / task or thread:** Write docs and README with screenshots
- **Commit / branch / PR:** 7bd3cd15814d5ebca2982843c80cb24805133cc0 / TandemForge claude/project-thread-fudnju
- **Area / components under test:** tandemforge-docs-shots (e2e test)
- **Machine:** cloud container

## What was tested and why

Retakes the TandemForge pictures for its README.md and docs/user-guide.md: every page of the app against the Python backend with demo data. Recorded here because TandemForge keeps its test evidence in this repository's HistoryTest. The commit is TandemForge's.

## How it was run

TandemForge apps/desktop: npm ci, vite build. Backend: packages/python/server.py with PYTHONPATH=src, TANDEMFORGE_FRONTEND_DIST=apps/desktop/dist, port 8799, in-memory DB with demo data, empty temporary TANDEMFORGE_P2PAI_NODE_DIR and TANDEMFORGE_P2PAI_CONNECTIONS_DIR. Then node scripts/docs-shots.mjs with the global Playwright (NODE_PATH).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 18, failed not counted, skipped not counted; exit code 0; duration 24.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

See TandemForge docs/user-guide.md section 15.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_225358Z_tandemforge-docs-shots_7bd3cd1`
