# 2026-11-15_212900Z_desktop_1180e96 — Desktop app release build with the view embedded, and a first use of the window (dk5)

- **Date (UTC) / duration:** 2026-11-15T21:29:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 1180e96a / #497
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Rebuild with npm run release after the dev-server finding; check that plain cargo build --release is now refused; then use the window: open the setup folder, hover hints, a choice that opens something (two confirmations), Show command and Status. Set up, Start and Stop were not pressed.

## How it was run

D:\p2p-ai-ci\dk5-build.cmd (npm ci, check, test, clippy -D warnings, cargo test, plain cargo build --release expected to fail, npm run release); then screen control on the window.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

npm ci, check, 6 view tests, clippy, 2 shell tests: pass. Plain cargo build --release: refused by the new compile_error! (exit 101, as intended). npm run release: exit 0, 10.75 MB exe. Window: all option groups drawn from options.json, the Docker compose tests box asked twice, then the preview read 'setup.sh --role both --docker-tests'. Status ran docker compose -p p2p-volunteer ps (exit 0). Hover hints appear as a popup; its text is drawn by msedgewebview2.exe, which screen control masks, so the hint text itself could not be read in the screenshot.

passed 6, failed 0, skipped not counted.

## Failures and analysis

Two small things to fix: the Node view showed a 'Your own gateway' group holding only the gateway id; Status showed only '(exit code 0)' when nothing exists yet. Fixed in 5f068814 (dk6).

## Verdict: partial

No reason recorded.

## How to reproduce

Run dk5-build.cmd with dk5-src-1180e96a.tar.gz (git archive of 1180e96a) in D:\p2p-ai-ci.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk5-build.cmd`: other evidence
- `artifacts/dk5-show-command-both.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk5.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_212900Z_desktop_1180e96`
