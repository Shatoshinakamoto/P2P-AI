# 2026-12-06_125800Z_native-sandbox_f193298 — Built-in native sandbox e2e on the Windows PC (windows-mxc), second run

- **Date (UTC) / duration:** 2026-12-06T12:58:00Z / 150.0 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** f193298a / claude/project-thread-tzb64y
- **Area / components under test:** native-sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Same e2e after the ceiling fix.

## How it was run

D:\p2p-ai-ci\nb3\nb-e2e.cmd

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

3 passed, then the sync answered 503 no_capacity: the gateway never confirmed the Windows runner. Partial log only (see the log's last line).

passed 3, failed 7, skipped not counted; duration 150.0 s.

## Failures and analysis

Root cause found by hand (next run of tools-probe): the gateway's Windows OS probe runs powershell.exe, which exits 0xC0000142 STATUS_DLL_INIT_FAILED under MXC with Win32k disabled. Fixed in edf83549.

## Verdict: fail

No reason recorded.

## How to reproduce

As the first PC run, at f193298a.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/nb-e2e-run2-partial.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_125800Z_native-sandbox_f193298`
