# 2026-12-06_105418Z_gateway_c7e28cd — Go gateway vet + tests with node-reported sizes (ADR-039 M3b-M3d)

- **Date (UTC) / duration:** 2026-12-06T10:54:18Z / 140.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c7e28cdfc7ae3ccb96e8425a35093eef15ec4306 / claude/project-thread-b9erpn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and the whole Go gateway suite after the slot claim reads node-reported params_b

## How it was run

cloud container; go vet ./... && go test -count=1 -timeout 25m ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 2 (packages); exit code 0; duration 140.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_105418Z_gateway_c7e28cd`
