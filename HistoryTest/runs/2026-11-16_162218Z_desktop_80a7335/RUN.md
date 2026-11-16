# 2026-11-16_162218Z_desktop_80a7335 — Desktop app R1: UI smoke test under the app CSP (light and dark)

- **Date (UTC) / duration:** 2026-11-16T16:22:18Z / 3.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 80a73354fd05ed51be04e7acaa4a4fe965bcffba / PR 512
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

The built React view in headless Chromium with a mocked Tauri IPC layer and the app's real CSP: every page renders, the Setup, join file, node approval and API key flows call the right commands with the right arguments, confirmations default to Cancel, a hostile node name renders as text, no CSP violations, page errors or remote requests

## How it was run

npm run build, then node tests/ui-smoke.mjs <folder>; Chromium from the build image's Playwright; screenshots attached

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 20, failed 0, skipped not counted; exit code 0; duration 3.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm run build && node tests/ui-smoke.mjs shots

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/home-light.png`: other evidence
- `artifacts/keys-dark.png`: other evidence
- `artifacts/nodes-dark.png`: other evidence
- `artifacts/nodes-light.png`: other evidence
- `artifacts/setup-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_162218Z_desktop_80a7335`
