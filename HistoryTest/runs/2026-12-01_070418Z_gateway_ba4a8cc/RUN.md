# 2026-12-01_070418Z_gateway_ba4a8cc — Go gateway full suite after ADR-039 M0

- **Date (UTC) / duration:** 2026-12-01T07:04:18Z / 138.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ba4a8ccdd169e46bbd08724cf7d689656ecce2e2 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet + go test ./... incl. TestAdvertRoleVectors

## How it was run

go vet ./... && go test ./... -count=1

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 2 (packages); exit code 0; duration 138.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ba4a8ccdd169` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_070418Z_gateway_ba4a8cc`
