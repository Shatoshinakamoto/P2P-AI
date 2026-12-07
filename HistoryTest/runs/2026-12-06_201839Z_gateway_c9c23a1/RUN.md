# 2026-12-06_201839Z_gateway_c9c23a1 — P11-4 until-solved-index and P11-8 solved-run bonus

- **Date (UTC) / duration:** 2026-12-06T20:18:39Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c9c23a17cde5319d52019af736988bac2e3414cf / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and the full gateway package with the new ladder_index and run_bonus tests

## How it was run

cd P2P-AI-Gateways/Go && go vet ./... && go test ./internal/gateway/

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

vet clean; ok internal/gateway 125.727s; index 25.55 vs fixed m=2 30.38 mean cost per solved task (19% more for fixed) under pass-11 priors

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `c9c23a17cde5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/p11.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_201839Z_gateway_c9c23a1`
