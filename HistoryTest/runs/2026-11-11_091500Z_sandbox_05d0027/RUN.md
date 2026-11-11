# 2026-11-11_091500Z_sandbox_05d0027 — dev-data-ubuntu2604 sandbox image: build, sandbox smoke, release trivy gate

- **Date (UTC) / duration:** 2026-11-11T09:15:00Z / 600.0 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 05d0027bb049b35e3dd8d10ddacb9ad25fed818f / local/datavariants
- **Area / components under test:** sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

New sandbox image dev-data-ubuntu2604 (dev-core-ubuntu2604 plus numpy, pandas, pyarrow from the dev-data hash lock, now with cp314 wheels). Checks build, probe, routing by python tools, a Parquet write/read job offline, and the release gate.

## How it was run

PC batch run-dv1.cmd part dvu: compose -p dvu-sbx with SANDBOX_TOOLKIT=dev-data-ubuntu2604 SMOKE_SANDBOX=1 SMOKE_SANDBOX_DEV_CORE=1 SMOKE_SANDBOX_DEV_DATA=1, smoke service, then trivy 0.76.1 --severity HIGH,CRITICAL --ignore-unfixed --timeout 30m.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `test PC, D:\p2p-ai-ci\logs` on 2026-11-11T13:52:19Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

up=0, smoke=0, 53 PASS 0 FAIL (probe confirmed, dev-data routed, Parquet job). trivy=0.

passed 53, failed 0, skipped 0; duration 600.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

All checks passed and the gate exited 0.

## How to reproduce

Check out commit `05d0027bb049` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dvu-sbx.log`: log of the run
- `logs/dvu-trivy.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_091500Z_sandbox_05d0027`
