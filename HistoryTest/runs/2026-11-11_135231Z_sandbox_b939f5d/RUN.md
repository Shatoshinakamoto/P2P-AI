# 2026-11-11_135231Z_sandbox_b939f5d — dev-data-ubi9 sandbox image re-run after the python3 -E -P probe fix

- **Date (UTC) / duration:** 2026-11-11T13:52:31Z / not recorded
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** b939f5df / local/datavariants
- **Area / components under test:** sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-check of the UBI 9 data preset; the earlier run 2026-11-11_092500Z_sandbox_05d0027 failed because python3 -I hid /usr/local site-packages from the probe (start time approximate).

## How it was run

PC batch run-dv2.cmd: clone of the dv-2 bundle, docker compose build of gateway, node and the sandbox image under its own project name with no host ports, smoke_sandbox.py with SMOKE_SANDBOX_DEV_DATA, then the release trivy gate (--severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 --timeout 30m) on the saved image tar.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `test PC, D:\p2p-ai-ci\logs` on 2026-11-11T14:25:00Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 53, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

53/53 smoke checks passed (numpy, pandas, pyarrow now confirmed by the gateway probe) and the trivy gate exited 0.

## How to reproduce

Copy batch/run-dv2.cmd and a bundle of local/datavariants to D:\p2p-ai-ci and run it; logs land in D:\p2p-ai-ci\logs.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dvr2-sbx.log`: log of the run
- `logs/dvr2-trivy.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_135231Z_sandbox_b939f5d`
