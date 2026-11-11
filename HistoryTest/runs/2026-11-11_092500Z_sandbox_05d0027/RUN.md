# 2026-11-11_092500Z_sandbox_05d0027 — dev-data-ubi9 sandbox image: smoke fails, probe misses the Python modules

- **Date (UTC) / duration:** 2026-11-11T09:25:00Z / 600.0 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 05d0027bb049b35e3dd8d10ddacb9ad25fed818f / local/datavariants
- **Area / components under test:** sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

New sandbox image dev-data-ubi9 (dev-core-ubi9 plus numpy, pandas, pyarrow, cp312 wheels). Same checks as the Ubuntu run.

## How it was run

PC batch run-dv1.cmd part dvr: compose -p dvr-sbx with SANDBOX_TOOLKIT=dev-data-ubi9 and the dev-data smoke, then trivy. Follow-up diagnosis: run-pyprobe.cmd ran python3 with different flags in the image (dvr-path.txt).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `test PC, D:\p2p-ai-ci\logs` on 2026-11-11T13:52:19Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

up=0, smoke=1: 51 PASS, 2 FAIL (dev-data run got 503 no runner; Parquet job not run). trivy=0.

passed 51, failed 2, skipped 0; duration 600.0 s.

## Failures and analysis

Product fault in the probe, not the image: the packages are installed (pip log) in /usr/local/lib64/python3.12/site-packages, but both probes ran 'python3 -I', and on RHEL/UBI -I (through -s) also drops /usr/local site-packages from sys.path, so find_spec found nothing and the capability record listed no numpy/pandas/pyarrow. dvr-path.txt shows -I and -s give False, -P and -E -P give True. Fix: probes use 'python3 -E -P' (commit 1246974).

## Verdict: fail

Two smoke checks failed.

## How to reproduce

Check out commit `05d0027bb049` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dvr-path.txt`: log of the run
- `logs/dvr-sbx.log`: log of the run
- `logs/dvr-trivy.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_092500Z_sandbox_05d0027`
