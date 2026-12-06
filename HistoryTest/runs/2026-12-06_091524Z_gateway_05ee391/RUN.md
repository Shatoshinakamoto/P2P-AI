# 2026-12-06_091524Z_gateway_05ee391 — Go gateway tests after ADR-039 M3a Dev-Orchestrator mode

- **Date (UTC) / duration:** 2026-12-06T09:15:24Z / 138.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 05ee3914d8ebf785e3ec85738cca4f631501bab7 (plus uncommitted changes) / M3a
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet + go test ./... in P2P-AI-Gateways/Go with orchestrator.go (GATEWAY_ROLE, lock-down, ORCH_SLOTS caps, advert role/open_slots); working tree = 05ee391 + uncommitted M3a

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 2 (packages); exit code 0; duration 138.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `05ee3914d8eb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_091524Z_gateway_05ee391`
