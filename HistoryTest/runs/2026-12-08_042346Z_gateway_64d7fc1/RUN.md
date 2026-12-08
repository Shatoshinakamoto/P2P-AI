# 2026-12-08_042346Z_gateway_64d7fc1 — ADR-056 licence registry flags, L0 serving rule, facts file, receipts: gateway + licence packages

- **Date (UTC) / duration:** 2026-12-08T04:23:46Z / 147.3 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 64d7fc1011b7dfb0d46fc594df8e6d3e5cbc96e6 / claude/project-thread-s9djwn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

internal/licence (mnpl-0.1, no-host, noHostForced OR/AND, receipts) and internal/gateway (licence_facts.go parse/load/config, 403 licence_conflict end to end, receipts headers, shipped deploy/model-licenses.json) plus the whole gateway package for regressions

## How it was run

gofmt, go vet, go test -count=1 on the two packages

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 147.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash /tmp/adr056_gw.sh from the repo root (script in command log)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_042346Z_gateway_64d7fc1`
