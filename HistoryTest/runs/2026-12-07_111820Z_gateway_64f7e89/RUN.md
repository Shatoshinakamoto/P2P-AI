# 2026-12-07_111820Z_gateway_64f7e89 — ADR-039 M6 groundwork: swarm places

- **Date (UTC) / duration:** 2026-12-07T11:18:20Z / 145.3 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 64f7e89ccf2299efd3c975bb3697b9c51fe0a404 / claude/project-thread-b9erpn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway gofmt, vet and all packages, incl. orchestrator_swarm_test.go (swarm half of Nexus pools)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 145.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `64f7e89ccf22` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_111820Z_gateway_64f7e89`
