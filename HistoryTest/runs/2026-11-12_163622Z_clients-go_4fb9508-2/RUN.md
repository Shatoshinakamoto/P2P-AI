# 2026-11-12_163622Z_clients-go_4fb9508-2 — client_sdk_e2e.py (go client) on Windows

- **Date (UTC) / duration:** 2026-11-12T16:36:22Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 4fb9508 / not recorded
- **Area / components under test:** clients-go (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

p2pai CLI against a real gateway and node over TLS.

## How it was run

python scripts/client_sdk_e2e.py

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd27-4fb9508` on 2026-11-12T16:36:22Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

24 passed, 1 failed, rc=1.

passed 24, failed 1, skipped not counted.

## Failures and analysis

FAIL: p2pai files download: same bytes, a new 0600 file. The check asserts (st_mode & 0o077) == 0, which cannot hold on NTFS (Python reports 0o666 there), the same cause as the SKIP of the secrets mode check in volunteer_stack_e2e. The download itself and the same-bytes comparison are not shown to have failed separately; the combined check needs a Windows-aware variant (skip the mode part on Windows). Test-setup/platform limitation, not a confirmed product fault.

## Verdict: partial

One of 25 checks fails for a platform reason.

## How to reproduce

python scripts/client_sdk_e2e.py on Windows with openssl from Git.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd27-clientsdk.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_163622Z_clients-go_4fb9508-2`
