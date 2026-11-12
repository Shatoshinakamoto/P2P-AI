# 2026-11-12_182634Z_sandbox-windows_5d1d0c1 — Sandbox runner (PR 441), elevated, sandbox and p2psandbox

- **Date (UTC) / duration:** 2026-11-12T18:26:34Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 5d1d0c1 / 441
- **Area / components under test:** sandbox-windows (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Sandbox runner (PR 441), elevated, sandbox and p2psandbox

## How it was run

Fresh git-bundle clone (default autocrlf=true) in D:\p2p-ai-ci on the Windows PC, Go 1.27.3; no Docker. Raw logs archived under logs/; whoami output reduced to the integrity label.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Both ok; runner and helper terminate=true (unprotected).

passed 2, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

All pass, elevated only.

## How to reproduce

Build a bundle of commit 5d1d0c1, clone it on Windows and run the test commands shown in the logs.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd31-5d1d0c1/about.txt`: log of the run
- `logs/rd31-5d1d0c1/rd31-done.txt`: log of the run
- `logs/rd31-5d1d0c1/rd31-env.log`: log of the run
- `logs/rd31-5d1d0c1/rd31-hash.txt`: log of the run
- `logs/rd31-5d1d0c1/rd31-sandbox-windows.log`: log of the run
- `logs/rd31-5d1d0c1/rd31-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182634Z_sandbox-windows_5d1d0c1`
