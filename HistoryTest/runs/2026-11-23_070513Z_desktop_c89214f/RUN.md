# 2026-11-23_070513Z_desktop_c89214f — Desktop UI smoke with the split model panel, light and dark

- **Date (UTC) / duration:** 2026-11-23T07:05:13Z / not recorded
- **Requested by / task or thread:** split sessions S5 thread
- **Commit / branch / PR:** c89214f1 / claude/project-thread-6ls8ie
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Every page of the built view under the real CSP against mocked IPC, including the new Models split panel (Start asks first, then Stop) after the merge with main.

## How it was run

P2P-AI-Desktop/app: vite build, then tests/ui-smoke.mjs in headless Chromium.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

74 passed, 0 failed in 19 s.

passed 74, failed 0, skipped not counted.

## Failures and analysis

Two earlier attempts on this branch were stopped: the new check clicked an ambiguous Start button, which left the dialog open so every later check waited 30 s. Fixed by scoping the click to the dialog and renaming Stop to Stop split model; the script now prints each check as it finishes.

## Verdict: pass

All checks passed.

## How to reproduce

cd P2P-AI-Desktop/app && npm run build && node tests/ui-smoke.mjs

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ui-smoke.log`: log of the run
- `logs/vite-build.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_070513Z_desktop_c89214f`
