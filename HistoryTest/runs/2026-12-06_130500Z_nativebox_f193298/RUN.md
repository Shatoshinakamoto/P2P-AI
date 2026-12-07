# 2026-12-06_130500Z_nativebox_f193298 — Which programs start inside windows-mxc with Win32k disabled (MXC default UI policy)

- **Date (UTC) / duration:** 2026-12-06T13:05:00Z / 20.0 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** f193298a / claude/project-thread-tzb64y
- **Area / components under test:** nativebox (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Diagnose the no_capacity: start common programs through p2p-nativebox run with MXC's default UiPolicy (disable=true).

## How it was run

D:\p2p-ai-ci\nb3\tools-probe.ps1: one contract request per program, workspace under LOCALAPPDATA, read roots System32, Windows and the program's parent folder.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Start: cmd, go, python, curl. Fail with 0xC0000142 (STATUS_DLL_INIT_FAILED): powershell, git, node, whoami.

passed 4, failed 4, skipped not counted; duration 20.0 s.

## Failures and analysis

Finding: Win32k must stay allowed for common tools; fixed in edf83549 (all other MXC UI limits kept).

## Verdict: fail

No reason recorded.

## How to reproduce

Run tools-probe.ps1 (command.txt) with a helper built before edf83549.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tools-probe-win32k-off.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_130500Z_nativebox_f193298`
