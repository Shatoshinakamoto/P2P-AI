# 2026-11-15_203846Z_load_f8ad853 — Chaos: node-b disconnected from the network at 60 s and reconnected at 120 s, python nodes

- **Date (UTC) / duration:** 2026-11-15T20:38:46Z / 205.0 s
- **Requested by / task or thread:** Network partition chaos run (enterprise-release thread)
- **Commit / branch / PR:** f8ad8530ef8bd79a0f45e5458279358312e184de / local/chaos-partition
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

First network-partition run (load-soak.sh --chaos partition, new): node-b loses its network for 60 s while 4 clients send 1.5 req/s, its open connections get no answer and no reset. Shows how long requests sent to node-b wait before they fail over, whether any fail, and whether node-b rejoins and serves again. Pass needs an error rate of at most 2 % and recovery in the last window.

## How it was run

bash scripts/load-soak.sh --lang python --chaos partition --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 205.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f8ad8530ef8b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/partition-python/chaos.log`: other evidence
- `artifacts/partition-python/load.log`: other evidence
- `artifacts/partition-python/metrics-end.txt`: other evidence
- `artifacts/partition-python/report.json`: other evidence
- `artifacts/partition-python/stack.log`: other evidence
- `artifacts/partition-python/stats.csv`: other evidence
- `artifacts/partition-python/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_203846Z_load_f8ad853`
