# 2026-11-15_195506Z_gateway_f9e6033 — Gateway failover wait (503 + Retry-After instead of 502 when the other node is full) on main 4de3d53: vet, full suite, r

- **Date (UTC) / duration:** 2026-11-15T19:55:06Z / 132.6 s
- **Requested by / task or thread:** thread: Close enterprise-release gaps (pushed by GPU thread)
- **Commit / branch / PR:** f9e603330edf9efedc0c548c1eb8fb31fed4dcc8 / claude/project-thread-ljozz5
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Cloud retest before merging the enterprise-gaps bundle: after a node fault, the gateway waits up to 2 s for a node that is only full, then answers a retryable 503 with Retry-After instead of 502; access log records failover_wait.

## How it was run

fo-check.sh: go vet ./...; go test -count=1 ./...; race detector on Failover/Scheduler/Limit/Latency/Log tests; docs bundle and API docs checks.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 1 (packages); exit code 0; duration 132.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash fo-check.sh <repo>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_195506Z_gateway_f9e6033`
