# 2026-11-15_203015Z_gateway_d056999 — Backend-crash DNS bound (node dns_opt) + failover re-plan pause 5-50 ms on main 202df90: gateway suite, race, compose, d

- **Date (UTC) / duration:** 2026-11-15T20:30:15Z / 133.3 s
- **Requested by / task or thread:** thread: Close enterprise-release gaps (pushed by GPU thread)
- **Commit / branch / PR:** d056999d2a73a0ee6ddfc5bc87018adadbc178df / claude/project-thread-ljozz5
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Cloud retest before merging the enterprise-gaps bundle: deploy/compose.yml node dns_opt timeout:1 attempts:2, and the gateway failover wait re-planning after 5 ms first, doubling to 50 ms.

## How it was run

ts-check.sh: go vet, full gateway suite, race on Failover/Scheduler tests; check_embed_wiring.sh (compose interpolation + hardening); compose config shows the node dns_opt; docs bundle and API docs checks.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 1 (packages); exit code 0; duration 133.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash ts-check.sh <repo>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_203015Z_gateway_d056999`
