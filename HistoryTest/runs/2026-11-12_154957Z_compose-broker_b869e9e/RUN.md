# 2026-11-12_154957Z_compose-broker_b869e9e — compose broker engine tests on Docker Desktop 29.9.2

- **Date (UTC) / duration:** 2026-11-12T15:49:57Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** b869e9e / not recorded
- **Area / components under test:** compose-broker (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Go engine integration tests of the compose broker (TestEngine*) against the Docker Desktop engine, with the real router and PC LAN addresses as probe URLs. Key question: does Docker Desktop honour isolation on internal networks.

## How it was run

docker build -f deploy/Dockerfile.compose-broker; docker run golang:1.27.4-alpine go test -run TestEngine ./internal/composebroker/ with the Docker socket mounted.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd24-b869e9e` on 2026-11-12T15:49:57Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

5/5 pass (Isolated, Outcomes, DiskBudget, PullByTag, Sweep). In TestEngineStackIsolated the client reported outside unreachable, names not resolved, CapEff 0, NoNewPrivs 1. No network_unsafe. --socket-gid prints 0 on Docker Desktop.

passed 5, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run run-rd24.cmd steps from Git Bash with MSYS_NO_PATHCONV=1.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd24-build.log`: log of the run
- `logs/rd24-engine.log`: log of the run
- `logs/rd24-env.log`: log of the run
- `logs/rd24-gid.log`: log of the run
- `logs/rd24-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_154957Z_compose-broker_b869e9e`
