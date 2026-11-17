# 2026-11-17_013706Z_desktop_02be839 — UI smoke 32/32 after the fixes from the R2 window check

- **Date (UTC) / duration:** 2026-11-17T01:37:06Z / 7.9 s
- **Requested by / task or thread:** desktop redesign R2 window check
- **Commit / branch / PR:** 02be839e6a01bf5be18c4a4603e044f7c8f12b0d / 512
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

The three fixes found in the real window on the PC (Home refresh after header Start/Stop, header button wrap, Why this node? wording with no nodes) plus every older check, light and dark, with the app's CSP.

## How it was run

npm test, npm run build, node tests/ui-smoke.mjs with Playwright Chromium 1280x860; screenshots in artifacts.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (packages); exit code 0; duration 7.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm test && npm run build && node tests/ui-smoke.mjs /tmp/shots

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/shots6/audit-dark.png`: other evidence
- `artifacts/shots6/containers-light.png`: other evidence
- `artifacts/shots6/explain-light.png`: other evidence
- `artifacts/shots6/gwsettings-light.png`: other evidence
- `artifacts/shots6/home-light.png`: other evidence
- `artifacts/shots6/keys-dark.png`: other evidence
- `artifacts/shots6/missions-dark.png`: other evidence
- `artifacts/shots6/nodes-dark.png`: other evidence
- `artifacts/shots6/nodes-light.png`: other evidence
- `artifacts/shots6/overview-dark.png`: other evidence
- `artifacts/shots6/overview-light.png`: other evidence
- `artifacts/shots6/setup-light.png`: other evidence
- `artifacts/shots6/tools-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_013706Z_desktop_02be839`
