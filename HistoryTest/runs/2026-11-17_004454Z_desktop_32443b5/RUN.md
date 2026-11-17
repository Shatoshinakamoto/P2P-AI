# 2026-11-17_004454Z_desktop_32443b5 — Desktop view tests, build and UI smoke 32/32 with the five new gateway pages (R2 slice 3)

- **Date (UTC) / duration:** 2026-11-17T00:44:54Z / 8.6 s
- **Requested by / task or thread:** desktop redesign R2 slice 3
- **Commit / branch / PR:** 32443b5b84651172283f8d5bd3aadb6e3d537243 / 512
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

The React view on the mocked IPC with the app's real CSP, light and dark: the five new pages (Why this node?, Missions, Federation, Experimental, Gateway settings) render, hostile node names, mission goals and member labels stay text, the settings check skips comments and sends NAME=value pairs, and every older page still works. Also the sidebar no longer makes short pages taller.

## How it was run

npm test (view and model unit tests), npm run build, then node tests/ui-smoke.mjs with Playwright Chromium at 1280x860; screenshots kept in artifacts.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (packages); exit code 0; duration 8.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm test && npm run build && node tests/ui-smoke.mjs /tmp/shots

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/shots4/audit-dark.png`: other evidence
- `artifacts/shots4/containers-light.png`: other evidence
- `artifacts/shots4/explain-light.png`: other evidence
- `artifacts/shots4/gwsettings-light.png`: other evidence
- `artifacts/shots4/home-light.png`: other evidence
- `artifacts/shots4/keys-dark.png`: other evidence
- `artifacts/shots4/missions-dark.png`: other evidence
- `artifacts/shots4/nodes-dark.png`: other evidence
- `artifacts/shots4/nodes-light.png`: other evidence
- `artifacts/shots4/overview-dark.png`: other evidence
- `artifacts/shots4/overview-light.png`: other evidence
- `artifacts/shots4/setup-light.png`: other evidence
- `artifacts/shots4/tools-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_004454Z_desktop_32443b5`
