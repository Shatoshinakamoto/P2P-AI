# 2026-11-12_182635Z_sandbox-windows_81db6ec — Sandbox runner, elevated (High), four packages

- **Date (UTC) / duration:** 2026-11-12T18:26:35Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 81db6ec / 441
- **Area / components under test:** sandbox-windows (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Sandbox runner, elevated (High), four packages

## How it was run

Fresh git-bundle clone (default autocrlf=true) in D:\p2p-ai-ci on the Windows PC, Go 1.27.3; no Docker. Raw logs archived under logs/; whoami output reduced to the integrity label.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

composebroker, webrunner ok; sandbox and p2psandbox FAIL.

passed 4, failed 2, skipped not counted.

## Failures and analysis

Same two test-side faults as rd33.

## Verdict: fail

Fails before the 310b9f0c fixes.

## How to reproduce

Build a bundle of commit 81db6ec, clone it on Windows and run the test commands shown in the logs.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd34-81db6ec/about.txt`: log of the run
- `logs/rd34-81db6ec/rd34-done.txt`: log of the run
- `logs/rd34-81db6ec/rd34-elevated-whoami.integrity.txt`: log of the run
- `logs/rd34-81db6ec/rd34-env.log`: log of the run
- `logs/rd34-81db6ec/rd34-hash.txt`: log of the run
- `logs/rd34-81db6ec/rd34-nonelev-done.txt`: log of the run
- `logs/rd34-81db6ec/rd34-nonelev-whoami.integrity.txt`: log of the run
- `logs/rd34-81db6ec/rd34-sandbox-windows-elevated.log`: log of the run
- `logs/rd34-81db6ec/rd34-sandbox-windows-nonelev.log`: log of the run
- `logs/rd34-81db6ec/rd34-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182635Z_sandbox-windows_81db6ec`
