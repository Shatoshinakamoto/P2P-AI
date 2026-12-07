# 2026-12-07_083033Z_desktop_00dcfa1 — Desktop ui-smoke after the mock and locator fixes (cloud, headless Chromium)

- **Date (UTC) / duration:** 2026-12-07T08:30:33Z / not recorded
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 00dcfa1ea080cad344cb0ee616e8e6d6062fe701 / claude/project-thread-vvj6e2 (ui-smoke fix PR)
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Whole desktop view smoke run in light and dark, including the new Task boards check; before the fix main failed ~20 checks per scheme after the Models page crashed on the mock's missing upstreams

## How it was run

cd P2P-AI-Desktop/app && npm ci && npm run build && node tests/ui-smoke.mjs <shots dir> (screenshots not committed)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

80 passed, 0 failed

passed 80, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm run build && node tests/ui-smoke.mjs /tmp/shots

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/smoke4.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_083033Z_desktop_00dcfa1`
