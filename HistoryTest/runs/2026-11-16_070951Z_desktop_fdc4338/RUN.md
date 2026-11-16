# 2026-11-16_070951Z_desktop_fdc4338 — Live setup log: Set up a gateway from the window on Windows (dk11)

- **Date (UTC) / duration:** 2026-11-16T07:09:51Z / not recorded
- **Requested by / task or thread:** restructure thread: live setup log
- **Commit / branch / PR:** fdc4338c / claude/project-thread-ewve7w (test harness at 9e514bbc)
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Check the live setup log end to end: press Set up in the window (Gateway role, own test folder) and see setup's lines arrive while it runs. This was also the first time Set up was pressed in the window on Windows.

## How it was run

dk11-build.cmd from a git archive of 9e514bbc (npm ci, check, view tests, clippy -D warnings, shell tests, plain release refused, npm run release). Window: Gateway view, folder D:\p2p-ai-ci\dk11\deploy\volunteer, public host 127.0.0.1, Set up. Fix 1 (a4dc77b0, plain path for setup.ps1): main.rs copied in, dk11-rebuild.cmd (clippy, shell tests, release), Set up again. Fix 2 (fdc4338c: log follows the newest line, CREATE_NO_WINDOW): main.rs and main.ts copied in, rebuild, Set up again with Replace. The final main.rs SHA-256 on the PC (a618f294...) equals fdc4338c's. dk11-down.sh at the end.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build 9e514bbc: every step exit 0, shell tests 3 of 3, plain release 101 (intended). First Set up: exit 1 at once, 'Join-Path : Cannot process argument because the value of argument drive is null' (setup.ps1 got \\?\D:\... from canonicalize). Rebuild with the fix: clippy 0, shell tests 4 of 4, release 0. Second Set up: lines appeared while it ran (setup: role gateway..., docker build steps, container states), exit code 0, gateway healthy; but the log stayed at its top and a PowerShell console window opened over the app. Rebuild with fix 2: clippy 0, shell tests 4 of 4, release 0. Third Set up (Replace ticked): no console window; the log followed the newest line (probe results, 'setup: probe-gateway: isolated', container states); finished. Long container names are masked as [hidden] (key-shaped). Down: left 0.

passed 5, failed 0, skipped not counted.

## Failures and analysis

Found and fixed in this run: setup.ps1 failed with a verbatim (\\?\) path; the log did not follow new lines; a console window opened on Windows.

## Verdict: pass

No reason recorded.

## How to reproduce

Copy dk11-src-9e514bbc.tar.gz to D:\p2p-ai-ci, run dk11-build.cmd, copy fdc4338c's src-tauri/src/main.rs and src/main.ts over it, run dk11-rebuild.cmd, then the window steps and dk11-down.sh. Or build fdc4338c directly.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk11-1-setup-ps1-failed.jpg`: other evidence
- `artifacts/dk11-2-live-log-running.jpg`: other evidence
- `artifacts/dk11-3-setup-done-exit-0.jpg`: other evidence
- `artifacts/dk11-4-log-follows-newest.jpg`: other evidence
- `artifacts/dk11-build.cmd`: other evidence
- `artifacts/dk11-down.sh`: other evidence
- `artifacts/dk11-rebuild.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk11-down.log`: log of the run
- `logs/dk11-rebuild.txt`: log of the run
- `logs/dk11-rebuild1.txt`: log of the run
- `logs/dk11.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_070951Z_desktop_fdc4338`
