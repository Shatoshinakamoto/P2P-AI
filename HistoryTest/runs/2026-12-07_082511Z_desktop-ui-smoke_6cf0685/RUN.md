# 2026-12-07_082511Z_desktop-ui-smoke_6cf0685 — ADR-038 E5: desktop UI smoke (fails on main too before the Split check)

- **Date (UTC) / duration:** 2026-12-07T08:25:11Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 6cf06858905696079e7012bd98c9c00e102d5d44 / not recorded
- **Area / components under test:** desktop-ui-smoke (e2e test)
- **Machine:** cloud container

## What was tested and why

tests/ui-smoke.mjs against the built app, to see the new Engine stat on the Split panel

## How it was run

npm ci; npm run build; node tests/ui-smoke.mjs; then the same on main's app sources (git stash) for comparison

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Both runs: 14 checks pass, then 'Node: Models shows served, loaded and in-memory models (R3)' times out and every later page check fails (navigation stuck, later the browser closes). The split check never reaches the panel. Same result with this change and on main 193452dd app sources, so the failure predates E5

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Pre-existing on main: Models page R3 check times out waiting for the 'in memory, 5.2 GB VRAM' row; later checks cascade

## Verdict: fail

Fails on main the same way; the Split engine stat is covered only by core split_info tests and the typecheck

## How to reproduce

Check out commit `6cf068589056` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ui-smoke-main.log`: log of the run
- `logs/ui-smoke.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_082511Z_desktop-ui-smoke_6cf0685`
