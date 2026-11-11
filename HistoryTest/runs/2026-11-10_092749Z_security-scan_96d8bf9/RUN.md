# 2026-11-10_092749Z_security-scan_96d8bf9 — Legacy bridge image rebuilt without cache and rescanned (PR #192)

- **Date (UTC) / duration:** 2026-11-10T09:27:49Z / 1094.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 96d8bf90b0d8e174a9e05641b142cc4797a3d9ac / not recorded
- **Area / components under test:** security-scan (scan test)
- **Machine:** user PC (Windows)

## What was tested and why

Verify the bridge image fix: pinned apt packages, pip removed, then trivy for fixable HIGH and CRITICAL findings.

## How it was run

Windows PC, plain docker build --no-cache from main 96d8bf9, check that pip is gone, trivy image scan.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:21:07Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build ok, pip absent (NO-PIP), fixable HIGH/CRITICAL: 0 (47 unfixed HIGH/CRITICAL without a fix version, tracked as accepted by the release gate).

passed not counted, failed not counted, skipped not counted; duration 1094.0 s.

## Failures and analysis

None.

## Verdict: pass

Gate condition met: no fixable HIGH or CRITICAL.

## How to reproduce

Check out commit `96d8bf90b0d8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/brg/brg-build.log`: log of the run
- `logs/brg/brg-clone.log`: log of the run
- `logs/brg/brg-dockerfile-check.txt`: log of the run
- `logs/brg/brg-done.txt`: log of the run
- `logs/brg/brg-nopip.log`: log of the run
- `logs/brg/brg-runner.log`: log of the run
- `logs/brg/brg-sha.txt`: log of the run
- `logs/brg/brg-summary.txt`: log of the run
- `logs/brg/brg-trivy.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_092749Z_security-scan_96d8bf9`
