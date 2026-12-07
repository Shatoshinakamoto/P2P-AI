# 2026-12-07_081319Z_desktop_f2dc16b — Desktop app view: tsc, vite build, ui-smoke vs main (cloud)

- **Date (UTC) / duration:** 2026-12-07T08:13:19Z / not recorded
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** f2dc16bb27d5b2288efc6ea30cd0538fb178857f / w2-local
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Boards panel in the Gateway view: type check, build, and the headless UI smoke run compared with the same run on origin/main c4182081

## How it was run

npm ci; npm run check; npm run build; node tests/ui-smoke.mjs (branch: stopped by a 600 s outer timeout during 'Containers and logs'; main: run to 20 light-mode and further dark-mode failures)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

tsc pass; vite build pass; ui-smoke: 14 passes on both; the 20 light-mode failures on this branch are the same checks that fail on main (Node: Models, Gateway pages, API keys ...), so pre-existing; branch run cut short by the outer timeout; no failure is new

passed 14, failed 20, skipped not counted.

## Failures and analysis

Pre-existing on main: Node Models/Activity/Security/Network/Files pages and Gateway page clicks time out (30 s). Not caused by this change; not investigated here.

## Verdict: partial

No reason recorded.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm run build && node tests/ui-smoke.mjs <shots dir>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/build.log`: log of the run
- `logs/ui-smoke-main.log`: log of the run
- `logs/ui-smoke.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_081319Z_desktop_f2dc16b`
