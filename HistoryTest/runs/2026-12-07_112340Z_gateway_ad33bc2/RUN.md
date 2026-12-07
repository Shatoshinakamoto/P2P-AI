# 2026-12-07_112340Z_gateway_ad33bc2 — ADR-039 M6: swarm places and grant gate

- **Date (UTC) / duration:** 2026-12-07T11:23:40Z / 145.0 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** ad33bc2c6823a739ac0af9982581673e5839e5b0 / claude/project-thread-b9erpn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway gofmt, vet and all packages after main (E10 PR 701) merged in, incl. orchestrator_swarm_test.go (swarm half, TestOrchSlotSwarmGate) and nexus_swarm_test.go

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 145.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ad33bc2c6823` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_112340Z_gateway_ad33bc2`
