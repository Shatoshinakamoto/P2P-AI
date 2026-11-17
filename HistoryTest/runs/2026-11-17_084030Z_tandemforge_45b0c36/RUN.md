# 2026-11-17_084030Z_tandemforge_45b0c36 — TandemForge desktop UI under the new strict CSP: every page, plus negative control

- **Date (UTC) / duration:** 2026-11-17T08:40:30Z / 17.8 s
- **Requested by / task or thread:** Sweep open security to-dos
- **Commit / branch / PR:** 45b0c36 / TandemForge claude/project-thread-1x3ij1
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

The desktop UI CSP drops 'unsafe-inline' (backend) and replaces csp:null (bundled). This checks that all 17 pages still render with zero CSP violations, and that the policy really refuses inline script and markup style attributes.

## How it was run

npm run build in apps/desktop; backend server.py serves dist/ on 127.0.0.1:8000; Playwright Chromium (preinstalled) opens each HashRouter route, listens for securitypolicyviolation events and CSP console errors; control.js injects an inline <script> and a style attribute through innerHTML.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 17.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash csp_check.sh <TandemForge checkout> <python with packages/python/requirements.txt> (scripts in artifacts/)

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/control.js`: other evidence
- `artifacts/csp_check.sh`: other evidence
- `artifacts/walk.js`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084030Z_tandemforge_45b0c36`
