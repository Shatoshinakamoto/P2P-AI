# 2026-11-12_182635Z_sandbox-windows_310b9f0 — Sandbox runner, elevated (High), four packages on 310b9f0c

- **Date (UTC) / duration:** 2026-11-12T18:26:35Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 310b9f0 / 441
- **Area / components under test:** sandbox-windows (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Sandbox runner, elevated (High), four packages on 310b9f0c

## How it was run

Fresh git-bundle clone (default autocrlf=true) in D:\p2p-ai-ci on the Windows PC, Go 1.27.3; no Docker. Raw logs archived under logs/; whoami output reduced to the integrity label.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All four ok. TestJobCannotEndAProtectedRunner SKIP (elevated by design); TestOpenLogFile PASS; SKIPs: TestKillAll, Docker engine tests, TestBrowseCommandLine (Windows).

passed 4, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

Pass with expected skips.

## How to reproduce

Build a bundle of commit 310b9f0, clone it on Windows and run the test commands shown in the logs.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd35-310b9f0/about.txt`: log of the run
- `logs/rd35-310b9f0/rd35-done.txt`: log of the run
- `logs/rd35-310b9f0/rd35-elevated-whoami.integrity.txt`: log of the run
- `logs/rd35-310b9f0/rd35-env.log`: log of the run
- `logs/rd35-310b9f0/rd35-hash.txt`: log of the run
- `logs/rd35-310b9f0/rd35-nonelev-done.txt`: log of the run
- `logs/rd35-310b9f0/rd35-nonelev-whoami.integrity.txt`: log of the run
- `logs/rd35-310b9f0/rd35-openlogfile-nonelev.log`: log of the run
- `logs/rd35-310b9f0/rd35-sandbox-windows-elevated.log`: log of the run
- `logs/rd35-310b9f0/rd35-sandbox-windows-nonelev.log`: log of the run
- `logs/rd35-310b9f0/rd35-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182635Z_sandbox-windows_310b9f0`
