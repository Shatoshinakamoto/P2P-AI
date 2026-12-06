# 2026-12-06_204508Z_licence_749f675 — Desktop licence panel in headless Chromium: per-project store (13 checks)

- **Date (UTC) / duration:** 2026-12-06T20:45:08Z / 2.4 s
- **Requested by / task or thread:** licence routing thread (desktop licence store)
- **Commit / branch / PR:** 749f6752ffaf3f4ec6c938b97e0623345c1b77a7 / not recorded
- **Area / components under test:** licence (e2e test)
- **Machine:** cloud container

## What was tested and why

LicencePanel built alone (harness in artifacts) and driven with Playwright: detection from a picked MIT LICENSE, switching projects keeps each project's choices and detected licence, saved-project list, no records for partial names, survives reload, planted hostile record ignored, no page errors

## How it was run

vite build of the harness, then node check.mjs (artifacts); Chromium preinstalled

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped not counted; exit code 0; duration 2.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `749f6752ffaf` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/check.mjs`: other evidence
- `artifacts/index.html`: other evidence
- `artifacts/main.tsx`: other evidence
- `artifacts/panel.png`: other evidence
- `artifacts/vite.config.mjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_204508Z_licence_749f675`
