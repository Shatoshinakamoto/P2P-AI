# 2026-11-11_090300Z_sandbox_f932a67 — dev-systems-ubi9 sandbox image: build, sandbox smoke, release trivy gate

- **Date (UTC) / duration:** 2026-11-11T09:03:00Z / 1500.0 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** f932a678f9aa9ac9843a918ff7f9568a536017fe / local/sysubi
- **Area / components under test:** sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

New sandbox image dev-systems-ubi9 (dev-core-ubi9 plus pinned UBI clang 21.1.8 and cmake 3.31.8, Go 1.27 and Rust 1.88 from digest-pinned images). Checks that it builds, the gateway probe confirms its toolchains, runs route by them, clang+cmake, Go and Rust build and run programs offline, and the release vulnerability gate passes.

## How it was run

PC batch run-sr1.cmd: clone bundle sr-1 into D:\p2p-ai-ci\sr, generate_env.py, docker compose -p sr-sbx -f deploy/compose.yml -f noports.yml --profile sandbox up --build with NODE_LANG=go SANDBOX_TOOLKIT=dev-systems-ubi9 SMOKE_SANDBOX=1 SMOKE_SANDBOX_DEV_CORE=1 SMOKE_SANDBOX_DEV_SYSTEMS=1, then the smoke service, then docker save + trivy 0.76.1 --severity HIGH,CRITICAL --ignore-unfixed --timeout 30m --exit-code 1.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `test PC, D:\p2p-ai-ci\logs` on 2026-11-11T13:48:18Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

up=0, smoke=0 with 55 PASS and 0 FAIL (probe confirmed, dev-systems routed, clang+cmake, go, rustc). trivy=0: no fixable HIGH/CRITICAL.

passed 55, failed 0, skipped 0; duration 1500.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

All smoke checks passed and the release gate exited 0.

## How to reproduce

Build the bundle of the commit, copy run-sr1.cmd (in /mnt/project-files/batch/) to the PC and run it; or run the same compose and trivy commands on any Docker host.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sr1-sbx.log`: log of the run
- `logs/sr1-trivy.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_090300Z_sandbox_f932a67`
