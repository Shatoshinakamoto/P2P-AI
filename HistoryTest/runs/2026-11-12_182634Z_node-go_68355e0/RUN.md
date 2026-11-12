# 2026-11-12_182634Z_node-go_68355e0 — Go node tests after the CRLF fix, plus Go gateway tests

- **Date (UTC) / duration:** 2026-11-12T18:26:34Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 68355e0 / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Go node tests after the CRLF fix, plus Go gateway tests

## How it was run

Fresh git-bundle clone (default autocrlf=true) in D:\p2p-ai-ci on the Windows PC, Go 1.27.3; no Docker. Raw logs archived under logs/; whoami output reduced to the integrity label.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

composebroker ok; gateway internal/gateway ok (93.5s), uploads ok.

passed 0, failed 1, skipped not counted.

## Failures and analysis

webrunner TestBrowseCommandLine still fails (fixed in 81db6ec2).

## Verdict: partial

One known test failure left.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182634Z_node-go_68355e0`
