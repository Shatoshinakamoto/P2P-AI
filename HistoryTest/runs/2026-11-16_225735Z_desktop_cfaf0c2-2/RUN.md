# 2026-11-16_225735Z_desktop_cfaf0c2-2 — Desktop app R2: UI smoke test, 26 of 26 (cloud)

- **Date (UTC) / duration:** 2026-11-16T22:57:35Z / not recorded
- **Requested by / task or thread:** desktop redesign R2 thread
- **Commit / branch / PR:** cfaf0c21 / 512
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

The built React view with the R2 pages, in headless Chromium under the app's real CSP with a mocked IPC layer, light and dark.

## How it was run

npm run build && npm run ui-smoke. New checks: Start streams Docker's lines through the channel; Gateway overview, Live jobs and Audit log render with a hostile node name and a hostile refused path shown as text and the Refused filter working; Containers and logs lists containers, filters the log (plain substring), shows script text as text and asks Rust for the clicked container with lines 200; Home shows its own container count (the R2 fix); the hidden chart table adds no page height.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

26 passed, 0 failed (13 checks x light and dark). No CSP violations, page errors or remote requests. Screenshots in artifacts/shots.

passed 26, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

all checks pass in both themes

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm run build && npm run ui-smoke

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/ui-smoke-shots/audit-dark.png`: other evidence
- `artifacts/ui-smoke-shots/containers-light.png`: other evidence
- `artifacts/ui-smoke-shots/home-light.png`: other evidence
- `artifacts/ui-smoke-shots/keys-dark.png`: other evidence
- `artifacts/ui-smoke-shots/nodes-dark.png`: other evidence
- `artifacts/ui-smoke-shots/nodes-light.png`: other evidence
- `artifacts/ui-smoke-shots/overview-dark.png`: other evidence
- `artifacts/ui-smoke-shots/overview-light.png`: other evidence
- `artifacts/ui-smoke-shots/setup-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/smoke.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_225735Z_desktop_cfaf0c2-2`
