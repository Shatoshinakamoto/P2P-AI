# 2026-11-17_065217Z_desktop_3a2d436 — Desktop view: build, unit tests and UI smoke with the header logo (after test fix)

- **Date (UTC) / duration:** 2026-11-17T06:52:17Z / 13.1 s
- **Requested by / task or thread:** Apply the new logo across all apps thread
- **Commit / branch / PR:** 3a2d4364a98f9e665e365e91e5b87568192930f2 / claude/project-thread-de9owl
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Same as run 2026-11-17_065057Z_desktop_cec3362 after narrowing the two XSS image checks to ignore only the header logo

## How it was run

npm run build; npm test; node tests/ui-smoke.mjs <shots>; Playwright Chromium preinstalled

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 42, failed 0, skipped not counted; exit code 0; duration 13.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm run build && npm test && node tests/ui-smoke.mjs

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/shots2/audit-dark.png`: other evidence
- `artifacts/shots2/containers-light.png`: other evidence
- `artifacts/shots2/explain-light.png`: other evidence
- `artifacts/shots2/federation-light.png`: other evidence
- `artifacts/shots2/gwsettings-light.png`: other evidence
- `artifacts/shots2/home-light.png`: other evidence
- `artifacts/shots2/keys-dark.png`: other evidence
- `artifacts/shots2/missions-dark.png`: other evidence
- `artifacts/shots2/nodes-dark.png`: other evidence
- `artifacts/shots2/nodes-light.png`: other evidence
- `artifacts/shots2/overview-dark.png`: other evidence
- `artifacts/shots2/overview-light.png`: other evidence
- `artifacts/shots2/setup-light.png`: other evidence
- `artifacts/shots2/tools-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_065217Z_desktop_3a2d436`
