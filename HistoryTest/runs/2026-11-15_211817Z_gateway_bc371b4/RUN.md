# 2026-11-15_211817Z_gateway_bc371b4 — Silent-node failover (GATEWAY_NODE_ACK_TIMEOUT_SEC), failover re-plan race fix, --chaos partition on main 33b8c4f: suite

- **Date (UTC) / duration:** 2026-11-15T21:18:17Z / 168.0 s
- **Requested by / task or thread:** thread: Close enterprise-release gaps (pushed by GPU thread)
- **Commit / branch / PR:** bc371b41873b718e5ec59b55c9249583d066e59d / claude/project-thread-ljozz5
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Cloud retest before merging the enterprise-gaps bundle: a job a silent attached node never acknowledges fails over after the ack timeout; held nodes that miss their next heartbeat leave routing; the PR 500 re-plan race fix; load-soak --chaos partition.

## How it was run

cp-check.sh: go vet; full gateway suite; failover/ack/scheduler/config-schema tests with -race -count=5; bash -n load-soak.sh; docs bundle and API docs checks.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 1 (packages); exit code 0; duration 168.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash cp-check.sh <repo>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_211817Z_gateway_bc371b4`
