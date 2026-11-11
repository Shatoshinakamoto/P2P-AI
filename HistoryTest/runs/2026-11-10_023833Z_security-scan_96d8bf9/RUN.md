# 2026-11-10_023833Z_security-scan_96d8bf9 — Legacy bridge image rebuild and trivy rescan, attempt 1 (invalid)

- **Date (UTC) / duration:** 2026-11-10T02:38:33Z / 24597.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 96d8bf90b0d8e174a9e05641b142cc4797a3d9ac / not recorded
- **Area / components under test:** security-scan (scan test)
- **Machine:** user PC (Windows)

## What was tested and why

Rebuild the legacy bridge image after PR #192 and rescan it with trivy.

## How it was run

Windows PC; run_bridge.py called run_pins.run_logged.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:21:07Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

The scan reports fixable findings, but it scanned an image built from the old Dockerfile.

passed not counted, failed not counted, skipped not counted; duration 24597.0 s.

## Failures and analysis

Harness fault: run_logged kept its working directory in the old pins clone, so the old Dockerfile was built. Not a product result.

## Verdict: invalid

Built the wrong source; superseded by the brg run.

## How to reproduce

Check out commit `96d8bf90b0d8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pins/pins-bridge-check.log`: log of the run
- `logs/pins/pins-build-bridge.log`: log of the run
- `logs/pins/pins-cleanup.log`: log of the run
- `logs/pins/pins-setup.log`: log of the run
- `logs/pins/pins-summary.status`: log of the run
- `logs/pins/pins-trivy-bridge.json`: log of the run
- `logs/pins/pins-trivy-summary.txt`: log of the run
- `logs/pins/pins-trivy.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_023833Z_security-scan_96d8bf9`
