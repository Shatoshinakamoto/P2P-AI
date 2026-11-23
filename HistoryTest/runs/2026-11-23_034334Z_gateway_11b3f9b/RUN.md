# 2026-11-23_034334Z_gateway_11b3f9b — Go gateway: full suite with -race after replicas phase 1 and the new agent tools, plus real Redis

- **Date (UTC) / duration:** 2026-11-23T03:43:34Z / 190.6 s
- **Requested by / task or thread:** roadmap rank 6 (gateway replicas phase 1)
- **Commit / branch / PR:** 11b3f9b1557727ce32d585984f5ce582ccd1bab8 (plus uncommitted changes) / claude/project-thread-2jylpu
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

All Go gateway packages after shared node approvals and the shared signing-key check (shared_nodes.go), on top of rerun_failures and format_check. P2P_TEST_REDIS_URL points at a local throw-away redis-server 127.0.0.1:6399 (no persistence), so the real-Redis tests run too, including the new TestSharedApprovalsRealRedis.

## How it was run

go test -race -count=1 ./... with GOTOOLCHAIN=go1.27.4 and P2P_TEST_REDIS_URL=redis://127.0.0.1:6399 (loopback, plaintext allowed on loopback only)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 2 (packages); exit code 0; duration 190.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `11b3f9b15577` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_034334Z_gateway_11b3f9b`
