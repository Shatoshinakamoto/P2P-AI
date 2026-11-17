# 2026-11-17_065057Z_desktop_cec3362 — Desktop view: build, unit tests and UI smoke with the header logo

- **Date (UTC) / duration:** 2026-11-17T06:50:57Z / 14.4 s
- **Requested by / task or thread:** Apply the new logo across all apps thread
- **Commit / branch / PR:** cec3362d30fdd84d71e76fea10512c610b0937b0 / claude/project-thread-de9owl
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

The desktop app's header mark is now the P2P-AI logo (public/logo.png) instead of an inline SVG, plus a PNG tab icon. Checks: tsc + vite build, node unit tests, and the headless UI smoke test under the app's real CSP with a new check that the logo loads (naturalWidth 64)

## How it was run

npm ci --ignore-scripts; npm run build; npm test; node tests/ui-smoke.mjs <shots> (Playwright Chromium preinstalled, NODE_PATH = global npm root)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 2, skipped 0 (packages); exit code 0; duration 14.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm run build && npm test && node tests/ui-smoke.mjs

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/shots/audit-dark.png`: other evidence
- `artifacts/shots/containers-light.png`: other evidence
- `artifacts/shots/explain-light.png`: other evidence
- `artifacts/shots/federation-light.png`: other evidence
- `artifacts/shots/gwsettings-light.png`: other evidence
- `artifacts/shots/home-light.png`: other evidence
- `artifacts/shots/keys-dark.png`: other evidence
- `artifacts/shots/missions-dark.png`: other evidence
- `artifacts/shots/nodes-dark.png`: other evidence
- `artifacts/shots/nodes-light.png`: other evidence
- `artifacts/shots/overview-dark.png`: other evidence
- `artifacts/shots/overview-light.png`: other evidence
- `artifacts/shots/setup-light.png`: other evidence
- `artifacts/shots/tools-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_065057Z_desktop_cec3362`
