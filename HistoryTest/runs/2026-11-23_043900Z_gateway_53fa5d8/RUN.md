# 2026-11-23_043900Z_gateway_53fa5d8 — PC Go gateway suite with the replica relay (replicas phase 2), run 1

- **Date (UTC) / duration:** 2026-11-23T04:39:00Z / not recorded
- **Requested by / task or thread:** replicas phase 2 thread
- **Commit / branch / PR:** 53fa5d8d / claude/project-thread-2jylpu
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Gateway replicas phase 2 (shared_relay.go, GATEWAY_REPLICA_RELAY): two replicas sharing one Redis (miniredis), a fake node attached to A, users on B. Focused run of the relay and phase 1 tests, then the whole Go gateway module.

## How it was run

Windows PC, hidden cmd window (run-rl1.cmd): shallow clone of claude/project-thread-2jylpu at b5f07f52, then the unpushed commit 53fa5d8d fetched from a git bundle (SHA-256 checked, see artifacts). go test -count=1 -v -run 'ReplicaRelay|SharedNode|SharedApprovals' ./internal/gateway/, then go test -count=1 ./...

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Focused run: 11 tests pass (6 relay tests: chat across replicas, tampered adverts, checked forward requests, tampered answer, home replica gone in 5.04 s, config; 3 phase 1 tests; 2 shared-node decode tests matched by the pattern); the two real-Redis tests skip (no P2P_TEST_REDIS_URL). Full module: 1 failure in internal/gateway, every other package ok.

passed 11, failed 1, skipped 2.

## Failures and analysis

TestConfigSchemaMatchesConfig: config.go reads GATEWAY_REPLICA_RELAY but the admin config schema (admin_ui.go configSchema) had no entry for it. Fixed in 9a5fc475 (schema row added); re-run as rl2.

## Verdict: fail

No reason recorded.

## How to reproduce

cd P2P-AI-Gateways/Go && go test -count=1 -v -run 'ReplicaRelay|SharedNode|SharedApprovals|ConfigSchema' ./internal/gateway/

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rl1-bundle-sha.txt`: other evidence
- `artifacts/rl1-sha.txt`: other evidence
- `artifacts/run-rl1.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rl1-go-focus.log`: log of the run
- `logs/rl1-go-test.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_043900Z_gateway_53fa5d8`
