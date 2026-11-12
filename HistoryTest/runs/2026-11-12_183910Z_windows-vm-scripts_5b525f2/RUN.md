# 2026-11-12_183910Z_windows-vm-scripts_5b525f2 — Windows VM OEM scripts config.ps1 / parse check on PowerShell 5.1

- **Date (UTC) / duration:** 2026-11-12T18:39:10Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 5b525f2 / 445
- **Area / components under test:** windows-vm-scripts (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Parse check of setup-runner.ps1 and config.ps1, and config.ps1 happy path and refusal path, on the Windows PC. setup-runner.ps1 itself was NOT run (it changes accounts, firewall and tasks).

## How it was run

Fresh bundle clone of 5b525f27, Windows PowerShell 5.1.26100 (powershell.exe), no Docker, no admin-only actions. Temp CD folders with gateway.id and a 64-hex gateway.pub.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd37-5b525f2` on 2026-11-12T18:39:10Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Parse check printed no errors. gateway.id gw-test: exit 0, runner.env with 8 lines. gateway.id gw;x: exit 2 expected, no runner.env (see rd37-rc.log).

passed 4, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

All four checks behaved as expected.

## How to reproduce

Run the three commands from PR 445's request in powershell.exe from a fresh clone.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd37-5b525f2/about.txt`: log of the run
- `logs/rd37-5b525f2/rd37-bad-env.log`: log of the run
- `logs/rd37-5b525f2/rd37-clone.log`: log of the run
- `logs/rd37-5b525f2/rd37-config-bad.log`: log of the run
- `logs/rd37-5b525f2/rd37-config-ok.log`: log of the run
- `logs/rd37-5b525f2/rd37-env.log`: log of the run
- `logs/rd37-5b525f2/rd37-parse.log`: log of the run
- `logs/rd37-5b525f2/rd37-rc.log`: log of the run
- `logs/rd37-5b525f2/rd37-runnerenv-lines.log`: log of the run
- `logs/rd37-5b525f2/rd37-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_183910Z_windows-vm-scripts_5b525f2`
