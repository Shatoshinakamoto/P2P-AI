# 2026-11-23_034534Z_tandemforge-node-ui_261eb38 — TandemForge P2P-AI node page: master gateway switch

- **Date (UTC) / duration:** 2026-11-23T03:45:34Z / 3.1 s
- **Requested by / task or thread:** Finish TandemForge and IDE thread
- **Commit / branch / PR:** 261eb38 / TandemForge PR 172
- **Area / components under test:** tandemforge-node-ui (e2e test)
- **Machine:** cloud container

## What was tested and why

The new 'Serve work from the P2P-AI master gateway' switch on the P2P-AI node page: shown with its hint, on by default, saved off through the UI and read back from the backend.

## How it was run

Built UI (npx vite build) served by the TandemForge backend on 127.0.0.1 with a per-launch token; Playwright Chromium. Script saved as an artifact.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 3.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `261eb38` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/tf_master_switch_ui.copy.mjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_034534Z_tandemforge-node-ui_261eb38`
