# 2026-11-21_155126Z_master-compose_cdd7b5c — ADR-032 phase 3: the Compose master (hub, registry, Stuns) on loopback, plus both local-run modes

- **Date (UTC) / duration:** 2026-11-21T15:51:26Z / 107.5 s
- **Requested by / task or thread:** thread: Plan master gateway and STUN opt-out
- **Commit / branch / PR:** cdd7b5c1ed606acc1aa32979cc7b2eb47c58c398 (plus uncommitted changes) / claude/project-thread-o1gemy
- **Area / components under test:** master-compose (integration test)
- **Machine:** cloud container

## What was tested and why

deploy/compose.yml with compose.local.yml and the stuns profile, made by master-init.sh --local-test: the master hub, registry and a self-registering P2P-AI-Stuns container; checks container hardening, that the internet configuration publishes only STUN UDP, and runs master_local.py against the containers and natively.

## How it was run

Cloud container (root, Docker 29.10 with a registry mirror for Docker Hub, the agent proxy CA passed as the build_ca secret). P2P-AI checkout on branch claude/project-thread-o1gemy at 119c002. Fresh stack (down -v) before the run. The tunnel profiles are rendered but not started: this network blocks trycloudflare.com.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

See logs.

passed 59, failed 0, skipped not counted; exit code 0; duration 107.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

deploy/master-init.sh --p2p-ai ../P2P-AI --local-test, then bash master-compose-tests.sh <P2P-AI-Private> <P2P-AI> (artifacts/)

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/master-compose-tests.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_155126Z_master-compose_cdd7b5c`
