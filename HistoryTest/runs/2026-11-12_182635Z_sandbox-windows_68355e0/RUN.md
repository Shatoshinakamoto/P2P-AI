# 2026-11-12_182635Z_sandbox-windows_68355e0 — Sandbox runner, restricted-token run

- **Date (UTC) / duration:** 2026-11-12T18:26:35Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 68355e0 / 441
- **Area / components under test:** sandbox-windows (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Sandbox runner, restricted-token run

## How it was run

Fresh git-bundle clone (default autocrlf=true) in D:\p2p-ai-ci on the Windows PC, Go 1.27.3; no Docker. Raw logs archived under logs/; whoami output reduced to the integrity label.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Both ok. Label stayed High, so not true medium integrity.

passed 2, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

Pass, but not true medium.

## How to reproduce

Build a bundle of commit 68355e0, clone it on Windows and run the test commands shown in the logs.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd32-68355e0/about.txt`: log of the run
- `logs/rd32-68355e0/rd32-done.txt`: log of the run
- `logs/rd32-68355e0/rd32-env.log`: log of the run
- `logs/rd32-68355e0/rd32-gw-go.log`: log of the run
- `logs/rd32-68355e0/rd32-hash.txt`: log of the run
- `logs/rd32-68355e0/rd32-node-go.log`: log of the run
- `logs/rd32-68355e0/rd32-nonelev-done.txt`: log of the run
- `logs/rd32-68355e0/rd32-nonelev-whoami.integrity.txt`: log of the run
- `logs/rd32-68355e0/rd32-runas.integrity.txt`: log of the run
- `logs/rd32-68355e0/rd32-sandbox-windows-nonelev.log`: log of the run
- `logs/rd32-68355e0/rd32-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182635Z_sandbox-windows_68355e0`
