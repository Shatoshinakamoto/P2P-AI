# 2026-11-11_145200Z_sandbox_9e79334 — Python node with a real p2psandbox runner (dev-core-debian12): sandbox smoke

- **Date (UTC) / duration:** 2026-11-11T14:52:00Z / 90.0 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 9e793341 / local/pyrunner
- **Area / components under test:** sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

First run of the Python node's run_job/cancel_run forwarding (#315) against a real runner container, with SMOKE_SANDBOX_NO_INPUTS=1 (the Python node does not download inputs by reference).

## How it was run

PC batch run-rp1.cmd: clone of rp-1.bundle (local/pyrunner 9e79334), NODE_LANG=python, SANDBOX_TOOLKIT=dev-core-debian12, GATEWAY_EXEC=all, P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock; docker compose -p rp1-sbx with noports.yml, --profile sandbox up --build --wait, then the smoke service (SMOKE_SANDBOX=1, SMOKE_SANDBOX_DEV_CORE=1, SMOKE_SANDBOX_NO_INPUTS=1), then down --volumes.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `test PC, D:\p2p-ai-ci\logs` on 2026-11-11T14:54:40Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 51, failed 0, skipped not counted; duration 90.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

up=0, 51/51 smoke checks passed (run, artifact, isolation, timeout, cancel, inputs refused with 503, probe, dev-core routing), smoke=0.

## How to reproduce

Copy batch/run-rp1.cmd and a bundle of local/pyrunner to D:\p2p-ai-ci and run it when no other compose project is building.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rp1-clone.log`: log of the run
- `logs/rp1-node.log`: log of the run
- `logs/rp1-sbx.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_145200Z_sandbox_9e79334`
