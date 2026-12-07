# 2026-12-06_130155Z_nativebox_edf8354 — Programs start inside windows-mxc with Win32k allowed

- **Date (UTC) / duration:** 2026-12-06T13:01:55Z / 20.0 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** edf83549 / claude/project-thread-tzb64y
- **Area / components under test:** nativebox (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of the tools probe after edf83549 (Win32k allowed, all other MXC UI limits on).

## How it was run

D:\p2p-ai-ci\nb3\tools-probe.ps1

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

8/8 start: cmd, powershell, git, node, go, python, curl, whoami. whoami shows the desktop user (MXC keeps the user's identity; output redacted).

passed 8, failed 0, skipped not counted; duration 20.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run tools-probe.ps1 with a helper built at edf83549 or later.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tools-probe-win32k-on.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_130155Z_nativebox_edf8354`
