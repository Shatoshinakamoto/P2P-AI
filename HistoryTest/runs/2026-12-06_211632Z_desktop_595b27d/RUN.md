# 2026-12-06_211632Z_desktop_595b27d — Desktop ui-smoke brought up to date with the bundled setup files and ADR-037 P1 defaults

- **Date (UTC) / duration:** 2026-12-06T21:16:32Z / 87.7 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 595b27d8ca08c89c791a0f7d0aba07090fd18015 (plus uncommitted changes) / not recorded
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

P2P-AI-Desktop/app/tests/ui-smoke.mjs after the fix for the 2026-12-06_204524Z_desktop_749f675 failure: mock answers setup_folder_info/prepare_setup/pick_folder, new check for the carried setup files, source-checkout field behind its link, several open-something confirmations answered, STUN public default, master sharing off by default, Windows VM label, and a failed check now cancels any dialog it left open

## How it was run

npm ci, npm run build, node tests/ui-smoke.mjs <shots> in headless Chromium under the app CSP, light and dark, default 30 s Playwright timeout

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 87.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm run build && node tests/ui-smoke.mjs /tmp/shots

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_211632Z_desktop_595b27d`
