# 2026-12-08_045915Z_gateway_b7c5a42 — ADR-051 R-1/R-2/RS-1: Reg.View, routing snapshot, ext packages

- **Date (UTC) / duration:** 2026-12-08T04:59:15Z / 194.5 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** b7c5a42fb09fc3f1a09ffc03f4d031e3688a5e9c / claude/project-thread-s9djwn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

R-1 hard guard, R-2 snapshot (rank equality vs live, concurrent rankers + writer under -race, capacity exact with a stale snapshot, removed node refused, copy independence, every Node field decided, settings), RS-1 ext registration rules and gateway ext routes/hooks, full gateway module, Rank1024 benchmarks

## How it was run

gofmt, go vet ./..., go test -race on the new tests, go test ./..., go test -bench Rank1024

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 4 (packages); exit code 0; duration 194.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash /tmp/adr051.sh from the repo root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_045915Z_gateway_b7c5a42`
