# 2026-11-15_142205Z_volunteer_12eb676 — setup.ps1 real start on the PC, output redirected: launcher stopped early

- **Date (UTC) / duration:** 2026-11-15T14:22:05Z / 20.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 12eb6765 / PR #493
- **Area / components under test:** volunteer (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

First real start of the volunteer stack through deploy/volunteer/setup.ps1 (not only --help and refusals), from Windows PowerShell 5.1 with output redirected to a log, as the desktop app will do.

## How it was run

.\setup.ps1 --force --models llama3.2:1b *> log, in D:/p2p-ai-ci/rs1/deploy/volunteer (setup.ps1 sha256 5d145efc...)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

The launcher ended with a NativeCommandError on gencert's first stderr line. Bash kept running and the stack came up (gateway, ollama-guard, sandbox, p2p-node), but the launcher no longer reported setup's exit code or output.

passed 0, failed 1, skipped not counted; duration 20.0 s.

## Failures and analysis

With ErrorActionPreference Stop, Windows PowerShell 5.1 turns a redirected native stderr line into a terminating error. Fixed by setting ErrorActionPreference to Continue just before running bash; setup.sh's own exit code is the result. Test test_stderr_redirected_keeps_setup_exit_code added.

## Verdict: fail

No reason recorded.

## How to reproduce

Windows PowerShell 5.1, setup.ps1 at 12eb6765: .\setup.ps1 --force --models llama3.2:1b *> log

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs1-ps1-e2e.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_142205Z_volunteer_12eb676`
