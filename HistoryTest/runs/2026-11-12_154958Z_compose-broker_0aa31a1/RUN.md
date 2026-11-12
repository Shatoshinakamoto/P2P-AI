# 2026-11-12_154958Z_compose-broker_0aa31a1 — volunteer stack hardening check with compose broker (PC, re-run of rd24)

- **Date (UTC) / duration:** 2026-11-12T15:49:58Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 0aa31a1 / not recorded
- **Area / components under test:** compose-broker (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

compose-hardening-check.py --running p2p-volunteer on the volunteer stack with the docker-tests profile.

## How it was run

As rd24, with the script path fixed.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd25-0aa31a1` on 2026-11-12T15:49:58Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

35 passed, 0 failed over p2p-node, sandbox, compose-broker, ollama-mock and gateway; broker log says network none.

passed 35, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts/compose-hardening-check.py --running p2p-volunteer --helper-image busybox@sha256:a7dbc319...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd25-brokerlog.log`: log of the run
- `logs/rd25-build.log`: log of the run
- `logs/rd25-down.log`: log of the run
- `logs/rd25-env.log`: log of the run
- `logs/rd25-hardening.log`: log of the run
- `logs/rd25-ps.log`: log of the run
- `logs/rd25-setup.log`: log of the run
- `logs/rd25-sha.txt`: log of the run
- `logs/rd25-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_154958Z_compose-broker_0aa31a1`
