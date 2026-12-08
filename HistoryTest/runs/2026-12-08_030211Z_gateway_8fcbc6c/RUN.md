# 2026-12-08_030211Z_gateway_8fcbc6c — Gateway: ADR-049 bandwidth score + explain on demand, ADR-052 climb-best, ADR-051 Rank1024 + ratchet, tool score gate

- **Date (UTC) / duration:** 2026-12-08T03:02:11Z / 159.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 8fcbc6cc05c16d67c4d6ba7d588565aaf17c4b7a / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet + full go test of the Go gateway module, plus BenchmarkRank1024

## How it was run

bash: go vet ./...; go test -count=1 ./...; go test -bench Rank1024 -benchtime 200x -benchmem

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 3 (packages); exit code 0; duration 159.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8fcbc6cc05c1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_030211Z_gateway_8fcbc6c`
