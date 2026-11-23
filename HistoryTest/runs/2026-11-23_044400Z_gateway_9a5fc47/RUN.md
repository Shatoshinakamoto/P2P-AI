# 2026-11-23_044400Z_gateway_9a5fc47 — PC Go gateway suite with the replica relay, run 2, plus real Redis tests

- **Date (UTC) / duration:** 2026-11-23T04:44:00Z / not recorded
- **Requested by / task or thread:** replicas phase 2 thread
- **Commit / branch / PR:** 9a5fc475 / claude/project-thread-2jylpu
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run after the rl1 failure (admin config schema missed GATEWAY_REPLICA_RELAY, fixed in 9a5fc475): the whole Go gateway module, then every real-Redis test (scheduler, keys, registry, phase 1 approvals and the new relay chat through two replicas) against a real Redis server.

## How it was run

Windows PC, hidden cmd window (run-rl2.cmd): shallow clone of claude/project-thread-2jylpu at b5f07f52, then the unpushed commits up to 9a5fc475 from a git bundle (SHA-256 in artifacts). go test -count=1 ./..., then a throwaway container redis:7.4-alpine (digest in redis.log) bound to 127.0.0.1:6391 with no persistence, P2P_TEST_REDIS_URL=redis://127.0.0.1:6391/0 go test -count=1 -v -run RealRedis ./internal/gateway/, then the container was removed.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Full module: every package ok (internal/gateway 182.7 s). Real Redis: 11 of 11 tests pass, including TestReplicaRelayRealRedis (Lua scripts, list and stream on a real server, relayed chat) and TestSharedApprovalsRealRedis.

passed 11, failed 0, skipped 0.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

cd P2P-AI-Gateways/Go && go test -count=1 ./... && P2P_TEST_REDIS_URL=redis://127.0.0.1:6391/0 go test -count=1 -v -run RealRedis ./internal/gateway/

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rl2-bundle-sha.txt`: other evidence
- `artifacts/rl2-sha.txt`: other evidence
- `artifacts/run-rl2.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rl2-go-realredis.log`: log of the run
- `logs/rl2-go-test.log`: log of the run
- `logs/rl2-redis.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_044400Z_gateway_9a5fc47`
